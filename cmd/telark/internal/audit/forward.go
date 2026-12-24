package audit

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/internal/releases/ingest"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/portforward"
	"k8s.io/client-go/transport/spdy"
	"k8s.io/streaming/pkg/httpstream"
)

// forward gives each connection its own port-forward, to the pod that is ready then: a restart replaces the pod.
func (o *options) forward(core kubernetes.Interface, config *rest.Config, service *corev1.Service) Dial {
	return func(ctx context.Context, _, _ string) (net.Conn, error) {
		pods, err := o.pods(ctx, core, service)
		if err != nil {
			return nil, err
		}
		at := slices.IndexFunc(pods, ready)
		if at < constants.DefaultInitValue {
			return nil, fmt.Errorf(constants.ErrAuditNotReady, o.kube.Namespace)
		}
		target := core.CoreV1().RESTClient().Post().Namespace(o.kube.Namespace).Resource(string(corev1.ResourcePods)).
			Name(pods[at].Name).SubResource(constants.PortForward).URL()
		conn, err := open(ctx, config, target)
		if err != nil {
			return nil, fmt.Errorf(constants.ErrAuditForward, pods[at].Name, err)
		}
		return conn, nil
	}
}

func ready(pod corev1.Pod) bool {
	return pod.DeletionTimestamp == nil && slices.ContainsFunc(pod.Status.Conditions, func(c corev1.PodCondition) bool {
		return c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue
	})
}

func open(ctx context.Context, config *rest.Config, target *url.URL) (net.Conn, error) {
	dialer, err := newDialer(config, target)
	if err != nil {
		return nil, err
	}
	// The dial's context ends with the dial, the port-forward with its connection.
	life, stop := context.WithCancel(context.WithoutCancel(ctx))
	opened, ended := make(chan struct{}), make(chan error, constants.DefaultIncrementValue)
	ports := []string{fmt.Sprintf(constants.AuditPorts, ingest.Port)}
	forwarder, err := portforward.NewOnAddressesForStreamingWithContext(
		life, dialer, []string{constants.Loopback}, ports, opened, io.Discard, io.Discard)
	if err != nil {
		stop()
		return nil, err
	}
	go func() { ended <- forwarder.ForwardPorts() }()
	select {
	case <-opened:
	case err := <-ended:
		stop()
		return nil, err
	case <-ctx.Done():
		stop()
		return nil, ctx.Err()
	}
	conn, err := connect(ctx, forwarder)
	if err != nil {
		stop()
		return nil, err
	}
	return &tunnel{Conn: conn, stop: stop}, nil
}

func connect(ctx context.Context, forwarder *portforward.PortForwarder) (net.Conn, error) {
	ports, err := forwarder.GetPorts()
	if err != nil {
		return nil, err
	}
	local := strconv.Itoa(int(ports[constants.DefaultInitValue].Local))
	return new(net.Dialer).DialContext(ctx, constants.NetworkTCP, net.JoinHostPort(constants.Loopback, local))
}

func (t *tunnel) Close() error {
	defer t.stop()
	return t.Conn.Close()
}

// WebSocket first, then SPDY for a proxy or an API server that refuses it, as kubectl does.
func newDialer(config *rest.Config, target *url.URL) (httpstream.Dialer, error) {
	transport, upgrader, err := spdy.RoundTripperFor(config)
	if err != nil {
		return nil, err
	}
	websocket, err := portforward.NewSPDYOverWebsocketDialerForStreaming(target, config)
	if err != nil {
		return nil, err
	}
	older := spdy.NewDialerForStreaming(upgrader, &http.Client{Transport: transport}, http.MethodPost, target)
	return portforward.NewFallbackDialerForStreaming(websocket, older, func(err error) bool {
		return httpstream.IsUpgradeFailure(err) || httpstream.IsHTTPSProxyError(err)
	}), nil
}
