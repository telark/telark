package audit

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/internal/releases/ingest"
)

func NewSender(dial Dial, trust *tls.Config, token, importer string, stderr io.Writer) *Sender {
	return &Sender{
		client: &http.Client{
			Transport: &http.Transport{DialContext: dial, TLSClientConfig: trust},
			Timeout:   constants.AuditTimeout,
		},
		header: http.Header{
			constants.HeaderAuth:        {constants.Bearer + token},
			constants.HeaderContentType: {ingest.ContentTypeLines},
			ingest.HeaderImporter:       {importer},
		},
		stderr: stderr,
	}
}

// Reach fails at once on what no retry mends, such as a refused port-forward or a certificate of another CA.
func (s *Sender) Reach(ctx context.Context) error {
	_, _, err := s.request(ctx, http.MethodGet, ingest.PathHealth, nil)
	return err
}

// Close ends the connection Reach and Import share, and its port-forward.
func (s *Sender) Close() {
	s.client.CloseIdleConnections()
}

func (s *Sender) Import(ctx context.Context, file io.Reader) (Counts, error) {
	pending := &batch{sender: s}
	lines := bufio.NewReaderSize(file, constants.AuditReadBytes)
	for {
		line, fits, end := readLine(lines)
		if end != nil && !errors.Is(end, io.EOF) {
			return pending.counts, fmt.Errorf(constants.ErrAuditReadFile, end)
		}
		err := pending.take(ctx, line, fits)
		if err == nil && end != nil {
			err = pending.flush(ctx)
		}
		if err != nil || end != nil {
			return pending.counts, err
		}
	}
}

func (b *batch) take(ctx context.Context, line []byte, fits bool) error {
	b.line++
	if fits && len(line) == constants.DefaultInitValue {
		return nil
	}
	cut, ok := readEvent(line)
	if !fits || !ok {
		if b.counts.Refused == constants.DefaultInitValue {
			b.counts.FirstRefused = b.line
		}
		b.counts.Refused++
		return nil
	}
	if b.events == ingest.MaxEvents || len(b.body)+len(line) >= constants.AuditBatchBytes {
		if err := b.flush(ctx); err != nil {
			return err
		}
	}
	b.body = append(append(b.body, line...), constants.LineEnd)
	b.events++
	if cut {
		b.cut++
	}
	return nil
}

func (b *batch) flush(ctx context.Context) error {
	if b.events == constants.DefaultInitValue {
		return nil
	}
	receipt, err := b.sender.send(ctx, b.body)
	if err != nil {
		return err
	}
	b.counts.Accepted += receipt.Accepted
	b.counts.Skipped += receipt.Skipped
	b.counts.Cut += b.cut
	// A new buffer, because a connection given up on can still be reading the old one.
	b.body, b.events, b.cut = nil, constants.DefaultInitValue, constants.DefaultInitValue
	return nil
}

// A lost answer doesn't say whether the batch was stored. The retry sends the same bytes, so the exporter knows the
// events again by their audit IDs.
func (s *Sender) send(ctx context.Context, body []byte) (ingest.Receipt, error) {
	receipt, again, err := s.post(ctx, body)
	for wait := constants.AuditFirstRetry; again && wait <= constants.AuditLastRetry; wait += wait {
		_, _ = fmt.Fprintf(s.stderr, constants.MsgAuditRetry, wait, err)
		select {
		case <-ctx.Done():
			return receipt, ctx.Err()
		case <-time.After(wait):
		}
		receipt, again, err = s.post(ctx, body)
	}
	return receipt, err
}

func (s *Sender) post(ctx context.Context, body []byte) (receipt ingest.Receipt, again bool, err error) {
	answer, status, err := s.request(ctx, http.MethodPost, ingest.PathImport, body)
	if err != nil {
		unanswered := status == constants.DefaultInitValue && ctx.Err() == nil
		return receipt, unanswered || status == http.StatusTooManyRequests || status >= http.StatusInternalServerError, err
	}
	if err := json.Unmarshal(answer, &receipt); err != nil {
		return receipt, true, fmt.Errorf(constants.ErrAuditReceipt, err)
	}
	return receipt, false, nil
}

func (s *Sender) request(ctx context.Context, method, path string, body []byte) (answer []byte, status int, err error) {
	request := &http.Request{
		Method:        method,
		URL:           &url.URL{Scheme: constants.AuditScheme, Host: constants.AppName, Path: path},
		Header:        s.header.Clone(),
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
	}
	response, err := s.client.Do(request.WithContext(ctx))
	if err != nil {
		return nil, constants.DefaultInitValue, err
	}
	defer func() { _ = response.Body.Close() }()
	answer, err = io.ReadAll(io.LimitReader(response.Body, constants.AuditReplyBytes))
	if err != nil {
		return nil, constants.DefaultInitValue, fmt.Errorf(constants.ErrAuditReceipt, err)
	}
	if response.StatusCode != http.StatusOK {
		return nil, response.StatusCode, fmt.Errorf(constants.ErrAuditAnswer, response.Status, bytes.TrimSpace(answer))
	}
	return answer, response.StatusCode, nil
}
