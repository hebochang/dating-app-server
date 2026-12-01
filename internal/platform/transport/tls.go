package transport

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"os"

	"github.com/99xiangqin/dating-app-server/internal/platform/config"
)

func TLS(c config.TLS, server bool) (*tls.Config, error) {
	certificate, err := tls.LoadX509KeyPair(c.CertFile, c.KeyFile)
	if err != nil {
		return nil, errors.New("cannot load RPC TLS certificate or key")
	}
	ca, err := os.ReadFile(c.CAFile)
	if err != nil {
		return nil, errors.New("cannot load RPC CA certificate")
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("RPC CA certificate is invalid")
	}
	t := &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: pool, Certificates: []tls.Certificate{certificate}}
	if server {
		t.ClientCAs, t.ClientAuth = pool, tls.RequireAndVerifyClientCert
	}
	return t, nil
}
