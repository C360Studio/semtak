package ca

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"strings"
	"testing"
	"time"
)

// Expected ends, worked out by hand from this instant: 730 days later is
// 2029-01-14 (2028 is a leap year), 3652 days later is 2037-01-14 (2028, 2032
// and 2036 are leap years, so ten years are 3653 days).
var testNow = time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.UTC) }

func newAuthority(t *testing.T, now time.Time) (root, issuing issuer) {
	t.Helper()
	root, err := newRoot(now)
	if err != nil {
		t.Fatal(err)
	}
	issuing, err = root.newIssuing(now)
	if err != nil {
		t.Fatal(err)
	}
	return root, issuing
}

func newServer(t *testing.T, i issuer, now time.Time, hosts ...string) issuer {
	t.Helper()
	server, err := i.newServer(hosts, now)
	if err != nil {
		t.Fatal(err)
	}
	return server
}

// verify checks a server certificate as a peer holding only the two authority
// certificates does.
func verify(cert *x509.Certificate, host string, at time.Time, authorities ...*x509.Certificate) error {
	roots, intermediates := x509.NewCertPool(), x509.NewCertPool()
	for _, a := range authorities {
		if a.Subject.String() == a.Issuer.String() {
			roots.AddCert(a)
		} else {
			intermediates.AddCert(a)
		}
	}
	_, err := cert.Verify(x509.VerifyOptions{Roots: roots, Intermediates: intermediates, DNSName: host, CurrentTime: at})
	return err
}

// spec: certificate-authority / Certificate profile
// spec: certificate-authority / Certificate purposes
func TestProfile(t *testing.T) {
	root, issuing := newAuthority(t, testNow)
	server := newServer(t, issuing, testNow)

	signing := x509.KeyUsageCertSign | x509.KeyUsageCRLSign
	serials := map[string]bool{}
	for _, tt := range []struct {
		name    string
		cert    *x509.Certificate
		end     time.Time
		usage   x509.KeyUsage
		isCA    bool
		pathLen int
	}{
		{"root", root.cert, day(2037, 1, 14), signing, true, 1},
		{"issuing", issuing.cert, day(2037, 1, 14), signing, true, 0},
		{"server", server.cert, day(2029, 1, 14), x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment, false, -1},
	} {
		c := tt.cert
		if key, ok := c.PublicKey.(*rsa.PublicKey); !ok || key.N.BitLen() != 2048 {
			t.Errorf("%s: key is not 2048-bit RSA", tt.name)
		}
		if c.SignatureAlgorithm != x509.SHA256WithRSA {
			t.Errorf("%s: signed with %v", tt.name, c.SignatureAlgorithm)
		}
		if !c.NotBefore.Equal(day(2027, 1, 14)) || !c.NotAfter.Equal(tt.end) {
			t.Errorf("%s: valid %v to %v", tt.name, c.NotBefore, c.NotAfter)
		}
		if c.KeyUsage != tt.usage || c.IsCA != tt.isCA || !c.BasicConstraintsValid || c.MaxPathLen != tt.pathLen {
			t.Errorf("%s: usage %b, CA %v, path length %d", tt.name, c.KeyUsage, c.IsCA, c.MaxPathLen)
		}
		if c.SerialNumber.BitLen() < 64 || serials[c.SerialNumber.String()] {
			t.Errorf("%s: serial %x is short or repeated", tt.name, c.SerialNumber)
		}
		serials[c.SerialNumber.String()] = true
	}
	if got := server.cert.ExtKeyUsage; len(got) != 2 || got[0] != x509.ExtKeyUsageClientAuth || got[1] != x509.ExtKeyUsageServerAuth {
		t.Errorf("server: extended usage %v", got)
	}

	if err := verify(server.cert, "localhost", testNow.Add(-23*time.Hour), root.cert, issuing.cert); err != nil {
		t.Errorf("device 23 hours behind: %v", err)
	}
	if err := verify(server.cert, "localhost", testNow.Add(-25*time.Hour), root.cert, issuing.cert); err == nil {
		t.Error("valid 25 hours before it was issued")
	}
}

// spec: certificate-authority / Certificate purposes
func TestServerCertificateIsNotAnAuthority(t *testing.T) {
	root, issuing := newAuthority(t, testNow)
	server := newServer(t, issuing, testNow)
	forged := newServer(t, server, testNow)
	if err := verify(forged.cert, "localhost", testNow, root.cert, issuing.cert, server.cert); err == nil {
		t.Error("a certificate signed by the server's key verified")
	}
}

// spec: certificate-authority / Certificate profile
func TestIssuerEnd(t *testing.T) {
	_, issuing := newAuthority(t, testNow)
	end := issuing.cert.NotAfter

	server := newServer(t, issuing, end.Add(-100*24*time.Hour))
	if !server.cert.NotAfter.Equal(end) {
		t.Errorf("issued with 100 days left: ends %v, the authority %v", server.cert.NotAfter, end)
	}
	newServer(t, issuing, end.Add(-time.Second))
	for _, now := range []time.Time{end, end.Add(time.Hour)} {
		if _, err := issuing.newServer(nil, now); err == nil || !strings.Contains(err.Error(), "2037-01-14") {
			t.Errorf("issuing at %v: got %v, want a refusal naming 2037-01-14", now, err)
		}
	}
}

// spec: certificate-authority / Issuer identification
func TestTwoAuthoritiesWithOneName(t *testing.T) {
	rootA, issuingA := newAuthority(t, testNow)
	rootB, issuingB := newAuthority(t, testNow)
	if rootA.cert.Subject.String() != rootB.cert.Subject.String() || issuingA.cert.Subject.String() != issuingB.cert.Subject.String() {
		t.Fatal("the display names are not fixed")
	}
	a, b := newServer(t, issuingA, testNow).cert, newServer(t, issuingB, testNow).cert
	both := []*x509.Certificate{rootA.cert, issuingA.cert, rootB.cert, issuingB.cert}
	for name, cert := range map[string]*x509.Certificate{"a": a, "b": b} {
		if err := verify(cert, "localhost", testNow, both...); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := verify(a, "localhost", testNow, rootB.cert, issuingB.cert); err == nil {
		t.Error("verified against the other authority alone")
	}
	if string(a.AuthorityKeyId) != string(issuingA.cert.SubjectKeyId) || len(a.AuthorityKeyId) == 0 {
		t.Error("the certificate does not carry its issuer's key identifier")
	}
}

// opaqueSigner hides its key's type, as a hardware key does.
type opaqueSigner struct{ key crypto.Signer }

func (s opaqueSigner) Public() crypto.PublicKey { return s.key.Public() }
func (s opaqueSigner) Sign(r io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	return s.key.Sign(r, digest, opts)
}

// spec: certificate-authority / Replaceable signing key
func TestOpaqueSigner(t *testing.T) {
	root, issuing := newAuthority(t, testNow)
	server := newServer(t, issuer{issuing.cert, opaqueSigner{issuing.signer}}, testNow)
	if err := verify(server.cert, "localhost", testNow, root.cert, issuing.cert); err != nil {
		t.Error(err)
	}

	wrong, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{Subject: pkix.Name{CommonName: "x"}}
	if _, err := (issuer{issuing.cert, wrong}).issue(template, wrong.Public(), 1, testNow); err == nil {
		t.Error("issued with a key that is not the authority's")
	}
}

// spec: certificate-authority / Server certificate names
func TestServerNames(t *testing.T) {
	root, issuing := newAuthority(t, testNow)
	server := newServer(t, issuing, testNow, "10.1.2.3", "tak.example.org", "box_1", "2001:db8::5", "localhost", "127.0.0.1")
	for _, host := range []string{"10.1.2.3", "tak.example.org", "box_1", "2001:db8::5", "localhost", "127.0.0.1", "::1"} {
		if err := verify(server.cert, host, testNow, root.cert, issuing.cert); err != nil {
			t.Errorf("%s: %v", host, err)
		}
	}
	for _, host := range []string{"10.1.2.4", "example.org"} {
		if err := verify(server.cert, host, testNow, root.cert, issuing.cert); err == nil {
			t.Errorf("%s: verified, but was not given", host)
		}
	}
	if d, i := len(server.cert.DNSNames), len(server.cert.IPAddresses); d != 3 || i != 4 {
		t.Errorf("%d names and %d addresses, want 3 and 4 without repeats", d, i)
	}

	for _, host := range []string{
		"", "https://tak.example.org", "10.1.2.3:8089", "tak.example.org:8089", "[::1]", "10.0.0.256", "10.1.2",
		"*.example.org", "a b", "-a", "a-", "a..b", "a.", "fe80::1%en0", strings.Repeat("a", 64), strings.Repeat("a.", 127) + "a",
	} {
		if _, err := issuing.newServer([]string{host}, testNow); err == nil {
			t.Errorf("%q was accepted", host)
		}
	}
}
