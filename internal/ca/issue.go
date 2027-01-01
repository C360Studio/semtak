// Package ca is SemTak's built-in certificate authority: a root, an issuing
// authority under it, and the certificates the issuing authority signs.
package ca

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"net"
	"regexp"
	"slices"
	"time"
)

// The profile recorded in docs/protocol/tls-and-pkcs12.md, except that the
// issuing authority lasts as long as the root. Every recorded TAK client uses
// 2048-bit RSA.
const (
	keyBits       = 2048
	authorityDays = 3652
	leafDays      = 730
	// backdate lets a device whose clock is up to a day behind accept a new
	// certificate.
	backdate = 24 * time.Hour
)

// issuer signs certificates. The signer may be a key file or a hardware key.
type issuer struct {
	cert   *x509.Certificate
	signer crypto.Signer
}

// issue signs template for pub, valid from a day before now for the given
// number of days, or until the issuer itself ends if that is sooner.
func (i issuer) issue(template *x509.Certificate, pub crypto.PublicKey, days int, now time.Time) (*x509.Certificate, error) {
	if !now.Before(i.cert.NotAfter) {
		return nil, fmt.Errorf("the authority %q ended on %s and can issue nothing", i.cert.Subject.CommonName, date(i.cert.NotAfter))
	}
	setValidity(template, days, now)
	if template.NotAfter.After(i.cert.NotAfter) {
		template.NotAfter = i.cert.NotAfter
	}
	return sign(template, i.cert, pub, i.signer)
}

func setValidity(template *x509.Certificate, days int, now time.Time) {
	template.NotBefore = now.Add(-backdate)
	template.NotAfter = now.Add(time.Duration(days) * 24 * time.Hour)
}

// sign relies on two defaults of x509.CreateCertificate: a random serial number
// when the template has none, and the parent's key identifier in the result,
// which is how a verifier tells two authorities with one name apart.
func sign(template, parent *x509.Certificate, pub crypto.PublicKey, signer crypto.Signer) (*x509.Certificate, error) {
	der, err := x509.CreateCertificate(rand.Reader, template, parent, pub, signer)
	if err != nil {
		return nil, fmt.Errorf("sign the certificate %q: %w", template.Subject.CommonName, err)
	}
	return x509.ParseCertificate(der)
}

func authorityTemplate(name string) *x509.Certificate {
	return &x509.Certificate{
		Subject:               pkix.Name{CommonName: name},
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
}

func newRoot(now time.Time) (issuer, error) {
	key, err := rsa.GenerateKey(rand.Reader, keyBits)
	if err != nil {
		return issuer{}, err
	}
	template := authorityTemplate("SemTak Root CA")
	template.MaxPathLen = 1
	setValidity(template, authorityDays, now)
	cert, err := sign(template, template, key.Public(), key)
	return issuer{cert, key}, err
}

func (i issuer) newIssuing(now time.Time) (issuer, error) {
	key, err := rsa.GenerateKey(rand.Reader, keyBits)
	if err != nil {
		return issuer{}, err
	}
	template := authorityTemplate("SemTak Issuing CA")
	template.MaxPathLenZero = true
	cert, err := i.issue(template, key.Public(), authorityDays, now)
	return issuer{cert, key}, err
}

// newServer issues a server certificate for hosts and for this machine itself.
func (i issuer) newServer(hosts []string, now time.Time) (issuer, error) {
	key, err := rsa.GenerateKey(rand.Reader, keyBits)
	if err != nil {
		return issuer{}, err
	}
	template := &x509.Certificate{
		Subject:               pkix.Name{CommonName: "SemTak Server"},
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	for _, host := range append([]string{"localhost", "127.0.0.1", "::1"}, hosts...) {
		if err := checkHost(host); err != nil {
			return issuer{}, err
		}
		if ip := net.ParseIP(host); ip == nil {
			if !slices.Contains(template.DNSNames, host) {
				template.DNSNames = append(template.DNSNames, host)
			}
		} else if !slices.ContainsFunc(template.IPAddresses, ip.Equal) {
			template.IPAddresses = append(template.IPAddresses, ip)
		}
	}
	cert, err := i.issue(template, key.Public(), leafDays, now)
	return issuer{cert, key}, err
}

// newClient issues a client certificate whose common name is the user.
func (i issuer) newClient(user string, now time.Time) (issuer, error) {
	key, err := rsa.GenerateKey(rand.Reader, keyBits)
	if err != nil {
		return issuer{}, err
	}
	template := &x509.Certificate{
		Subject:               pkix.Name{CommonName: user},
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
	cert, err := i.issue(template, key.Public(), leafDays, now)
	return issuer{cert, key}, err
}

// A name whose last label is all digits is a mistyped address, not a name.
var (
	hostName     = regexp.MustCompile(`^([A-Za-z0-9_]([A-Za-z0-9_-]{0,61}[A-Za-z0-9_])?\.)*[A-Za-z0-9_]([A-Za-z0-9_-]{0,61}[A-Za-z0-9_])?$`)
	numericLabel = regexp.MustCompile(`(^|\.)[0-9]+$`)
)

// checkHost refuses a value that would give a certificate matching nothing,
// such as a URL or an address with a port.
func checkHost(host string) error {
	if net.ParseIP(host) != nil {
		return nil
	}
	if len(host) > 253 || !hostName.MatchString(host) || numericLabel.MatchString(host) {
		return fmt.Errorf("%q is not a host name or an IP address; give it without a scheme or port", host)
	}
	return nil
}

func date(t time.Time) string { return t.UTC().Format("2006-01-02 15:04 UTC") }
