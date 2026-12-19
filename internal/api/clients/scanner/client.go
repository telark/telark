package scanner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/constants"
	eps "github.com/telark/telark/internal/api/endpoints/scanner"
	imagedata "github.com/telark/telark/internal/api/images"
	"github.com/telark/telark/internal/api/router"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
)

// Client signs each call instead of sending the pod's ServiceAccount token, as the shared client would: the scanner
// parses untrusted images, and a token it was handed could be replayed to the other services.
type Client struct {
	url  string
	key  string
	http *http.Client
}

func New(address, key string) *Client {
	return &Client{url: address, key: key, http: &http.Client{Timeout: requestTimeout}}
}

// URL is the scanner's address from another pod: it runs in discovery's pod, behind discovery's Service.
func URL() string {
	return fmt.Sprintf(urlFormat, base.HTTP, base.GetServiceName(base.Discovery), port)
}

// LocalURL is the scanner's address from discovery, its pod neighbor.
func LocalURL() string {
	return fmt.Sprintf(urlFormat, base.HTTP, localHost, port)
}

func (e *StatusError) Error() string {
	return fmt.Sprintf(string(constants.ErrScannerStatus), e.Status)
}

func (c *Client) Findings(ctx context.Context, digest string, query imagedata.ScanFindingsQuery) (*imagedata.ScanFindingsPage, error) {
	params := url.Values{paramOffset: {strconv.Itoa(query.Offset)}, paramLimit: {strconv.Itoa(query.Limit)}, paramSeverity: {query.Severity}}
	target := strings.ReplaceAll(router.Pattern(eps.Findings), digestVariable, url.PathEscape(digest)) + constants.QuerySeparator + params.Encode()
	page := &imagedata.ScanFindingsPage{}
	return page, c.call(ctx, base.Get, target, nil, page)
}

func (c *Client) Diff(ctx context.Context, a, b string) (*imagedata.ScanDiff, error) {
	target := router.Pattern(eps.Diff) + constants.QuerySeparator + url.Values{paramA: {a}, paramB: {b}}.Encode()
	diff := &imagedata.ScanDiff{}
	return diff, c.call(ctx, base.Get, target, nil, diff)
}

func (c *Client) Scan(ctx context.Context, image imagedata.RegistryImage) error {
	body, _ := json.Marshal(image)
	return c.call(ctx, base.Post, router.Pattern(eps.Scans), body, nil)
}

func (c *Client) Pulls(ctx context.Context) ([]string, error) {
	var waiting imagedata.ScanPulls
	if err := c.call(ctx, base.Get, router.Pattern(eps.Pulls), nil, &waiting); err != nil {
		return nil, err
	}
	return waiting.Repositories, nil
}

func (c *Client) AnswerPull(ctx context.Context, token imagedata.ScanPullToken) error {
	body, _ := json.Marshal(token)
	return c.call(ctx, base.Post, router.Pattern(eps.Pulls), body, nil)
}

func (c *Client) call(ctx context.Context, method base.Method, target string, body []byte, into any) error {
	req, err := http.NewRequestWithContext(ctx, string(method), c.url+target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	signature, _ := xauthz.SignRequest(c.key, string(method), target, body, time.Now())
	req.Header.Set(imagedata.ScanSignatureHeader, signature)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return &StatusError{Status: resp.StatusCode}
	}
	if into == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxAnswerBytes)).Decode(&struct {
		Data any `json:"data"`
	}{Data: into})
}
