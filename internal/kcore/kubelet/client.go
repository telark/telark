package kubelet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"

	"github.com/telark/telark/internal/kcore/constants"
	"k8s.io/client-go/rest"
)

var errRedirect = errors.New(string(constants.ErrKubeletRedirect))

// NewClient verifies each kubelet's serving certificate against cfg's CA (the cluster's) and sends only what tokens
// mints, never cfg's own token. insecure skips the certificate check and nothing else.
func NewClient(cfg *rest.Config, tokens *Tokens, port int, insecure bool) (*Client, error) {
	tls := rest.TLSClientConfig{CAFile: cfg.CAFile, CAData: cfg.CAData}
	if insecure {
		tls = rest.TLSClientConfig{Insecure: true}
	}
	transport, err := rest.TransportFor(&rest.Config{TLSClientConfig: tls})
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrKubeletTransport), err)
	}
	return &Client{port: port, http: &http.Client{
		Transport: &bearer{base: transport, tokens: tokens}, Timeout: constants.KubeletTimeout,
		// The transport adds the token to every request, so a redirect would hand it to wherever it points.
		CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect },
	}}, nil
}

// Storage reads /stats/summary: the bytes each container writes to the node and each pod's claim usage.
func (c *Client) Storage(ctx context.Context, host string) (Storage, error) {
	var doc summaryDoc
	err := c.get(ctx, host, constants.KubeletSummaryPath, constants.KubeletAcceptJSON, constants.KubeletMaxSummaryBytes, func(body io.Reader) error {
		return json.NewDecoder(body).Decode(&doc)
	})
	if err != nil {
		return nil, err
	}
	out := make(Storage, len(doc.Pods))
	for i := range doc.Pods {
		pod := &doc.Pods[i]
		stored := PodStorage{Containers: make(map[string]uint64, len(pod.Containers))}
		for j := range pod.Containers {
			stored.Containers[pod.Containers[j].Name] = used(pod.Containers[j].Rootfs) + used(pod.Containers[j].Logs)
		}
		for _, volume := range pod.Volumes {
			if volume.PVCRef != nil && volume.UsedBytes != nil {
				stored.Volumes += *volume.UsedBytes
			}
		}
		out[PodRef{Namespace: pod.PodRef.Namespace, Name: pod.PodRef.Name}] = stored
	}
	return out, nil
}

func used(fs *fsDoc) uint64 {
	if fs == nil || fs.UsedBytes == nil {
		return constants.ZeroValue
	}
	return *fs.UsedBytes
}

// Counters reads /metrics/cadvisor and keeps only the series this package names, of the pods keep accepts.
func (c *Client) Counters(ctx context.Context, host string, keep func(PodRef) bool) (Counters, error) {
	out := Counters{}
	err := c.get(ctx, host, constants.KubeletCadvisorPath, constants.KubeletAcceptText, constants.KubeletMaxMetricsBytes, func(body io.Reader) error {
		return scan(body, func(s sample) {
			ref := PodRef{Namespace: s.labels[constants.KubeletLabelNamespace], Name: s.labels[constants.KubeletLabelPod]}
			if keep(ref) {
				out.add(ref, s)
			}
		})
	})
	if err != nil {
		return nil, err
	}
	for _, pod := range out {
		pod.sumInterfaces()
	}
	return out, nil
}

func (c *Client) get(ctx context.Context, host, path, accept string, limit int64, decode func(io.Reader) error) error {
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf(string(constants.ErrKubeletHost), host)
	}
	target := url.URL{Scheme: constants.KubeletScheme, Host: net.JoinHostPort(addr.String(), strconv.Itoa(c.port)), Path: path}
	// A URL built from an IP address and a fixed path always parses.
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), http.NoBody)
	req.Header.Set(constants.KubeletAccept, accept)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf(string(constants.ErrKubeletRequest), host, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf(string(constants.ErrKubeletStatus), host, path, resp.StatusCode)
	}
	body := &countingReader{r: io.LimitReader(resp.Body, limit+constants.SingleItem)}
	err = decode(body)
	if body.read > limit {
		return fmt.Errorf(string(constants.ErrKubeletTooLarge), host, path, limit)
	}
	if err != nil {
		return fmt.Errorf(string(constants.ErrKubeletDecode), host, path, err)
	}
	return nil
}

func (r *countingReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.read += int64(n)
	return n, err
}
