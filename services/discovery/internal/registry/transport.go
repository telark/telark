package registry

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"

	"github.com/telark/telark/services/discovery/internal/constants"
)

// errRefused marks an answer the reader will not follow or trust, whatever the registry says next.
var (
	errRefused        = errors.New(string(constants.ErrRegistryRefused))
	errTooLarge       = errors.New(string(constants.ErrRegistryOversize))
	errAuthentication = errors.New(string(constants.ErrRegistryAuthentication))
	errMissing        = errors.New(string(constants.ErrRegistryMissing))
	errUnavailable    = errors.New(string(constants.ErrRegistryUnavailable))
)

// NewTransport dials no loopback, link-local (the cloud metadata address), multicast or unspecified address, whatever
// name resolved to it: an image name, a redirect and a token realm all come from outside.
func NewTransport() *http.Transport {
	dialer := &net.Dialer{Timeout: constants.RegistryDialTimeout, Control: refuseUnsafeDial}
	return &http.Transport{
		Proxy:                  nil, // with HTTPS_PROXY the dial would check the proxy's address, not the registry's
		DialContext:            dialer.DialContext,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:    constants.RegistryRequestTimeout,
		ResponseHeaderTimeout:  constants.RegistryRequestTimeout,
		IdleConnTimeout:        constants.RegistryIdleTimeout,
		MaxIdleConns:           constants.RegistryMaxIdleConns,
		MaxResponseHeaderBytes: constants.RegistryMaxHeaderBytes,
		ForceAttemptHTTP2:      true,
	}
}

// A dial address is always an IP and a port: one that is not parses to the invalid address, which is refused.
func refuseUnsafeDial(_, address string, _ syscall.RawConn) error {
	at, _ := netip.ParseAddrPort(address)
	return refuse(at.Addr())
}

// safeHost passes a name, since the dial checks what it resolves to, and refuses an unsafe address written as one.
func safeHost(host string) error {
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return nil
	}
	return refuse(addr)
}

func refuse(addr netip.Addr) error {
	addr = addr.Unmap()
	if !addr.IsValid() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsMulticast() || addr.IsUnspecified() {
		return fmt.Errorf(string(constants.ErrRegistryUnsafeAddress), errRefused, addr)
	}
	return nil
}
