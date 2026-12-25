package testutil

import (
	"context"
	"io"
	"net"
	"net/http"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/streaming/pkg/httpstream"
	"k8s.io/streaming/pkg/httpstream/spdy"
)

const (
	portForwardPath     = "/portforward"
	portForwardProtocol = "portforward.k8s.io"
	network             = "tcp"
)

// It speaks only SPDY, so the CLI's WebSocket attempt gets a plain answer, as from a proxy that can't upgrade it.
func (f *FakeCluster) forward(w http.ResponseWriter, r *http.Request) {
	if f.cluster.Held != nil {
		f.cluster.Held <- struct{}{}
		<-f.cluster.Held
		return
	}
	if _, err := httpstream.Handshake(r, w, []string{portForwardProtocol}); err != nil {
		return
	}
	spdy.NewResponseUpgrader().UpgradeResponse(w, r, func(stream httpstream.Stream, replied <-chan struct{}) error {
		go f.join(stream, replied)
		return nil
	})
}

func (f *FakeCluster) join(stream httpstream.Stream, replied <-chan struct{}) {
	<-replied
	defer func() { _ = stream.Close() }()
	if stream.Headers().Get(corev1.StreamType) != corev1.StreamTypeData {
		return
	}
	target, err := new(net.Dialer).DialContext(context.Background(), network, f.cluster.Listener)
	if err != nil {
		return
	}
	go func() {
		_, _ = io.Copy(target, stream)
		_ = target.Close()
	}()
	_, _ = io.Copy(stream, target)
}
