package audit

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/releases/ingest"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

var (
	lg = logger.NewCustomLogger(logPrefix)

	errEmptyToken = errors.New(errEmptyText)
	errSameToken  = errors.New(errSameText)
)

func NewServer(cfg Config, sink Sink) (*Server, error) {
	webhook, err := readToken(cfg.WebhookTokenFile, nameWebhook)
	if err != nil {
		return nil, err
	}
	imports, err := readToken(cfg.ImportTokenFile, nameImport)
	if err != nil {
		return nil, err
	}
	if webhook == imports {
		return nil, errSameToken
	}
	pair := &certificate{certFile: cfg.CertFile, keyFile: cfg.KeyFile}
	if err := pair.load(pair.stat()); err != nil {
		return nil, fmt.Errorf(errLoadCert, err)
	}
	server := &Server{}
	// An import holds none of the webhook's slots, or a slow one would cost audit events.
	pushed := &handler{server: server, sink: sink, slots: make(chan struct{}, webhookSlots),
		route: route{input: model.InputWebhook, mediaType: ingest.ContentTypeJSON, decode: Decode}}
	imported := &handler{server: server, sink: sink, slots: make(chan struct{}, importSlots),
		route: route{input: model.InputFile, mediaType: ingest.ContentTypeLines, decode: DecodeLines}}
	mux := http.NewServeMux()
	mux.HandleFunc(methodPost+ingest.PathWebhook, webhook.guard(pushed.webhook))
	mux.HandleFunc(methodPost+ingest.PathImport, imports.guard(imported.imports))
	mux.HandleFunc(methodGet+ingest.PathHealth, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	server.Server = &http.Server{
		Addr:              cfg.Addr,
		Handler:           mux,
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: pair.current},
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
	}
	return server, nil
}

// Truncated counts the stored webhook events whose bodies the API server had cut off. An import counts its own.
func (s *Server) Truncated() uint64 { return s.truncated.Load() }

// Skipped counts the events of stored batches that are neither a write nor a session.
func (s *Server) Skipped() uint64 { return s.skipped.Load() }

// count comes after the batch is stored: one sent again after a failure counts once.
func (s *Server) count(input string, events []model.Event, skipped int) {
	if skipped > none {
		s.skipped.Add(uint64(skipped))
	}
	if input != model.InputWebhook {
		return
	}
	for i := range events {
		if events[i].Truncated {
			s.truncated.Add(one)
		}
	}
}

func readToken(path, name string) (token, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return token{}, fmt.Errorf(errReadToken, name, err)
	}
	text := strings.TrimSpace(string(raw))
	if text == emptyString {
		return token{}, fmt.Errorf(errReadToken, name, errEmptyToken)
	}
	return sha256.Sum256([]byte(text)), nil
}

func (t token) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		given, found := strings.CutPrefix(r.Header.Get(headerAuth), bearer)
		sum := sha256.Sum256([]byte(given))
		if !found || subtle.ConstantTimeCompare(sum[:], t[:]) != one {
			http.Error(w, msgToken, http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (h *handler) webhook(w http.ResponseWriter, r *http.Request) {
	h.receive(w, r, emptyString)
}

func (h *handler) imports(w http.ResponseWriter, r *http.Request) {
	importer := clean(r.Header.Get(ingest.HeaderImporter), maxUserBytes)
	if importer == emptyString {
		http.Error(w, msgImporter, http.StatusBadRequest)
		return
	}
	h.receive(w, r, importer)
}

func (h *handler) receive(w http.ResponseWriter, r *http.Request, importer string) {
	input := h.route.input
	mediaType, _, err := mime.ParseMediaType(r.Header.Get(headerType))
	if err != nil || mediaType != h.route.mediaType || r.Header.Get(headerEncoding) != emptyString {
		http.Error(w, msgType, http.StatusUnsupportedMediaType)
		return
	}
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	default:
		http.Error(w, msgBusy, http.StatusTooManyRequests)
		return
	}
	events, skipped, err := h.route.decode(http.MaxBytesReader(w, r.Body, ingest.MaxBodyBytes), input, importer)
	if err != nil {
		refuse(w, input, err)
		return
	}
	if err := h.sink.Take(r.Context(), events); err != nil {
		lg.Error(fmt.Sprintf(logSink, len(events), input, err.Error()))
		http.Error(w, msgUnavailable, http.StatusServiceUnavailable)
		return
	}
	h.server.count(input, events, skipped)
	w.Header().Set(headerType, ingest.ContentTypeJSON)
	if err := json.NewEncoder(w).Encode(ingest.Receipt{Accepted: len(events), Skipped: skipped}); err != nil {
		lg.Warn(fmt.Sprintf(logReceipt, input, err.Error()))
	}
}

func refuse(w http.ResponseWriter, input string, err error) {
	lg.Warn(fmt.Sprintf(logBody, input, err.Error()))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) || errors.Is(err, errEvents) {
		http.Error(w, msgTooLarge, http.StatusRequestEntityTooLarge)
		return
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		http.Error(w, msgSlow, http.StatusServiceUnavailable)
		return
	}
	http.Error(w, msgBody, http.StatusBadRequest)
}
