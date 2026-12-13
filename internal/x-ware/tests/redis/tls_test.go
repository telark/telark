package redis

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/telark/telark/internal/x-ware/redis/core"
)

const (
	serviceUser    = "exporter"
	caFileName     = "ca.crt"
	caFilePerm     = 0o600
	pemCertificate = "CERTIFICATE"
	certLifetime   = time.Hour
	certSerial     = 1
	enabled        = "true"
	notBoolean     = "maybe"
	notPEM         = "not a certificate"
)

func TestInitClient_Username(t *testing.T) {
	t.Setenv(core.EnvRedisUsername, serviceUser)

	client, err := core.InitClient()
	if err != nil {
		t.Fatalf("InitClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Client.Close() })

	if got := client.Client.Options().Username; got != serviceUser {
		t.Errorf("Username = %q, want %q", got, serviceUser)
	}
	if client.Client.Options().TLSConfig != nil {
		t.Error("TLS is on without REDIS_TLS_ENABLED")
	}
}

func TestInitClient_TLS(t *testing.T) {
	server, trusted := selfSigned(t)
	_, other := selfSigned(t)
	host, port := startTLSPingStub(t, server)
	dir := t.TempDir()
	cases := map[string]struct {
		enabled string
		caFile  string
		initErr bool
		pingErr bool
	}{
		"the server's CA":        {enabled: enabled, caFile: writeFile(t, dir, "trusted", trusted)},
		"another CA":             {enabled: enabled, caFile: writeFile(t, dir, "other", other), pingErr: true},
		"a missing CA file":      {enabled: enabled, caFile: filepath.Join(dir, "missing"), initErr: true},
		"a CA file with no cert": {enabled: enabled, caFile: writeFile(t, dir, "empty", []byte(notPEM)), initErr: true},
		"no CA file":             {enabled: enabled, initErr: true},
		"not a boolean":          {enabled: notBoolean, initErr: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv(core.EnvRedisHost, host)
			t.Setenv(core.EnvRedisPort, port)
			t.Setenv(core.EnvRedisTLSEnabled, c.enabled)
			t.Setenv(core.EnvRedisTLSCAFile, c.caFile)

			client, err := core.InitClient()
			if (err != nil) != c.initErr {
				t.Fatalf("InitClient error = %v, want an error: %t", err, c.initErr)
			}
			if c.initErr {
				return
			}
			t.Cleanup(func() { _ = client.Client.Close() })
			if got := client.Client.Options().TLSConfig.MinVersion; got != tls.VersionTLS12 {
				t.Errorf("MinVersion = %x, want TLS 1.2", got)
			}
			if err := client.Client.Ping(t.Context()).Err(); (err != nil) != c.pingErr {
				t.Fatalf("Ping error = %v, want an error: %t", err, c.pingErr)
			}
		})
	}
}

func startTLSPingStub(t *testing.T, certificate tls.Certificate) (host, port string) {
	t.Helper()
	plain, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", stubListenAddr)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ln := tls.NewListener(plain, &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12})
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveStub(conn)
		}
	}()

	host, port, err = net.SplitHostPort(plain.Addr().String())
	if err != nil {
		t.Fatalf("split addr: %v", err)
	}
	return host, port
}

// One certificate that is its own CA and names the stub's loopback address.
func selfSigned(t *testing.T) (certificate tls.Certificate, caPEM []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(certSerial),
		Subject:               pkix.Name{CommonName: serviceUser},
		NotBefore:             time.Now().Add(-certLifetime),
		NotAfter:              time.Now().Add(certLifetime),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pem.EncodeToMemory(&pem.Block{Type: pemCertificate, Bytes: der})
}

func writeFile(t *testing.T, dir, name string, body []byte) string {
	t.Helper()
	path := filepath.Join(dir, name+caFileName)
	if err := os.WriteFile(path, body, caFilePerm); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}
