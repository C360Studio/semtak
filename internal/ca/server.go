package ca

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
)

// LoadServer reads what a listener needs from the authority at dir: the
// server's key and certificate, and the authorities a client certificate must
// lead to. It refuses damaged files: without the issuing certificate every ATAK
// client would be refused, since ATAK sends only its own.
func LoadServer(dir string) (tls.Certificate, *x509.CertPool, error) {
	fail := func(err error) (tls.Certificate, *x509.CertPool, error) { return tls.Certificate{}, nil, err }
	given := dir
	dir, err := resolveDir(given)
	if errors.Is(err, fs.ErrNotExist) {
		return fail(fmt.Errorf("%w. To create an authority there, run:\n  %s", err, commandLine(given, "ca init -host <address>")))
	} else if err != nil {
		return fail(err)
	}
	path := filepath.Join(dir, serverFile)
	pair, err := tls.LoadX509KeyPair(path, path)
	if err != nil {
		return fail(fmt.Errorf("load %s: %w", path, err))
	}
	// LoadX509KeyPair skips a block it cannot read.
	if len(pair.Certificate) != 2 {
		return fail(fmt.Errorf("%s is damaged: it holds %d certificates, not the server's and the issuing one", path, len(pair.Certificate)))
	}
	issuing, err := x509.ParseCertificate(pair.Certificate[1])
	if err != nil {
		return fail(fmt.Errorf("%s is damaged: %w", path, err))
	}
	if err := pair.Leaf.CheckSignatureFrom(issuing); err != nil {
		return fail(fmt.Errorf("the second certificate in %s did not issue the first: %w", path, err))
	}
	authorities, err := readAuthorities(filepath.Join(dir, trustFile), issuing)
	if err != nil {
		return fail(err)
	}
	pool := x509.NewCertPool()
	for _, cert := range authorities {
		pool.AddCert(cert)
	}
	return pair, pool, nil
}

// ReplaceServerCommand returns the command that gives the authority at dir a
// new server certificate.
func ReplaceServerCommand(dir string) string { return commandLine(dir, "ca server -host <address>") }
