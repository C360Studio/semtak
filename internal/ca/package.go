package ca

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

// The layouts are those of docs/protocol/data-packages.md. Only the one for
// ATAK was read in the app's own code.
const (
	prefFile      = "config.pref"
	packageFolder = "semtak/" // any name will do
	// Where an app looks for a certificate, whatever its path in the zip.
	certFolder = "cert/"
)

// credentials are what a package gives a user's app to connect with.
type credentials struct {
	user                 string
	cert                 *x509.Certificate
	identity, trustStore []byte // PKCS#12
}

// loadCredentials returns the newest certificate of name that an app can use,
// with its files. unread names the records it had to skip because they cannot
// be read; the server refuses those certificates too.
func loadCredentials(dir, name string, now time.Time) (c credentials, unread, err error) {
	home, err := userHome(dir, name)
	if err != nil {
		return c, nil, err
	}
	records, unread := userRecords(home, name)
	var reasons []string
	for _, r := range records {
		path := filepath.Join(home, serialName(r.cert))
		var reason string
		switch {
		case r.cancelled:
			reason = "cancelled"
		case now.After(r.cert.NotAfter):
			reason = "ended"
		case now.Before(r.cert.NotBefore):
			reason = "not valid yet"
		case pemOnly(path, name):
			reason = "made with -pem, for other programs"
		default:
			// An older certificate may be on another device, so a fault in
			// this one's files must not lead to it.
			c, err = readCredentials(dir, path, name, r.cert)
			return c, unread, err
		}
		if !slices.Contains(reasons, reason) {
			reasons = append(reasons, reason)
		}
	}
	if unread != nil {
		reasons = append(reasons, "unreadable")
	}
	if len(reasons) == 0 {
		reasons = []string{"none was issued"}
	}
	return c, unread, fmt.Errorf("%s has no certificate that a TAK app can use (%s). This machine's clock says %s; if that is right, issue one with:\n  %s",
		name, strings.Join(reasons, "; "), date(now), commandLine(dir, "user renew "+name))
}

// pemOnly tells a certificate issued as PEM files from one issued for TAK apps
// that has lost a file: clientFiles never writes both kinds.
func pemOnly(path, name string) bool {
	has := func(file string) bool {
		_, err := os.Lstat(filepath.Join(path, file))
		return !errors.Is(err, fs.ErrNotExist)
	}
	return (has("key.pem") || has("ca.pem")) && !has(identityFile(name)) && !has(trustStore)
}

// readCredentials reads the PKCS#12 files in path and checks that they are
// whole, belong to cert and trust the authority in dir.
func readCredentials(dir, path, name string, cert *x509.Certificate) (credentials, error) {
	c := credentials{user: name, cert: cert}
	authorities, err := readCerts(filepath.Join(dir, trustFile))
	if err != nil {
		return c, err
	}
	if len(authorities) != 2 {
		return c, fmt.Errorf("%s does not hold exactly the root and the issuing certificate", filepath.Join(dir, trustFile))
	}
	unusable := func(file string, err error) error {
		return fmt.Errorf("%s cannot be used, so no package was written: %w. Issue a new certificate with:\n  %s", filepath.Join(path, file), err, commandLine(dir, "user renew "+name))
	}

	if c.identity, err = os.ReadFile(filepath.Join(path, identityFile(name))); err != nil {
		return c, unusable(identityFile(name), err)
	}
	key, held, _, err := pkcs12.DecodeChain(c.identity, p12Password)
	if err == nil && !held.Equal(cert) {
		err = errors.New("it holds another certificate than the one recorded beside it")
	}
	if err == nil {
		// DecodeChain does not compare the two.
		if private, ok := key.(*rsa.PrivateKey); !ok || !private.PublicKey.Equal(cert.PublicKey) {
			err = errors.New("its private key does not belong to its certificate")
		}
	}
	if err != nil {
		return c, unusable(identityFile(name), err)
	}

	if c.trustStore, err = os.ReadFile(filepath.Join(path, trustStore)); err != nil {
		return c, unusable(trustStore, err)
	}
	trusted, err := pkcs12.DecodeTrustStore(c.trustStore, p12Password)
	if err == nil && !slices.EqualFunc(trusted, authorities, (*x509.Certificate).Equal) {
		err = fmt.Errorf("it does not hold the authority in %s", filepath.Join(dir, trustFile))
	}
	if err != nil {
		return c, unusable(trustStore, err)
	}
	// Last, so that a whole folder from another authority is reported as such.
	if err := cert.CheckSignatureFrom(authorities[1]); err != nil {
		return c, unusable(identityFile(name), fmt.Errorf("the authority in %s did not issue its certificate: %w", dir, err))
	}
	return c, nil
}

// packed is one file in a zip.
type packed struct {
	path string
	data []byte
}

// atakPackage uses the layout and keys ATAK's importer reads.
func atakPackage(c credentials, host string, port int, now time.Time) ([]byte, error) {
	pref, err := marshal(preferences{Blocks: []prefBlock{connection(host, port,
		text("caLocation0", certFolder+trustStore),
		text("caPassword0", p12Password),
		text("certificateLocation0", certFolder+identityFile(c.user)),
		text("clientPassword0", p12Password),
	)}})
	if err != nil {
		return nil, err
	}
	return withManifest(c.user, []parameter{{"onReceiveImport", "true"}, {"onReceiveDelete", "true"}}, []packed{
		{packageFolder + prefFile, pref},
		{packageFolder + trustStore, c.trustStore},
		{packageFolder + identityFile(c.user), c.identity},
	}, now)
}

// itakPackage has no folder and no manifest, and its certificate keys have no
// number. The sources disagree; the recorded facts call this the best supported.
func itakPackage(c credentials, host string, port int, now time.Time) ([]byte, error) {
	pref, err := marshal(preferences{Blocks: []prefBlock{
		connection(host, port),
		{Version: 1, Name: "com.atakmap.app_preferences", Entries: []prefEntry{
			text("caLocation", certFolder+trustStore),
			text("caPassword", p12Password),
			text("certificateLocation", certFolder+identityFile(c.user)),
			text("clientPassword", p12Password),
		}},
	}})
	if err != nil {
		return nil, err
	}
	return zipped([]packed{{prefFile, pref}, {trustStore, c.trustStore}, {identityFile(c.user), c.identity}}, now)
}

// wintakPackage wraps the package for ATAK in another, as two servers do.
func wintakPackage(c credentials, host string, port int, now time.Time) ([]byte, error) {
	inner, err := atakPackage(c, host, port, now)
	if err != nil {
		return nil, err
	}
	return withManifest(c.user, nil, []packed{{packageFolder + c.user + ".zip", inner}}, now)
}

type manifest struct {
	XMLName    xml.Name    `xml:"MissionPackageManifest"`
	Version    int         `xml:"version,attr"`
	Parameters []parameter `xml:"Configuration>Parameter"`
	Contents   []content   `xml:"Contents>Content"`
}

type parameter struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type content struct {
	Ignore bool   `xml:"ignore,attr"`
	Path   string `xml:"zipEntry,attr"`
}

// withManifest zips files under a manifest that lists them, with a new uid.
func withManifest(user string, extra []parameter, files []packed, now time.Time) ([]byte, error) {
	m := manifest{Version: 2, Parameters: append([]parameter{{"uid", rand.Text()}, {"name", "SemTak " + user}}, extra...)}
	for _, f := range files {
		m.Contents = append(m.Contents, content{Path: f.path})
	}
	data, err := marshal(m)
	if err != nil {
		return nil, err
	}
	return zipped(append([]packed{{"MANIFEST/manifest.xml", data}}, files...), now)
}

type preferences struct {
	XMLName xml.Name    `xml:"preferences"`
	Blocks  []prefBlock `xml:"preference"`
}

type prefBlock struct {
	Version int         `xml:"version,attr"`
	Name    string      `xml:"name,attr"`
	Entries []prefEntry `xml:"entry"`
}

// prefEntry has its key first because ATAK looks for the text "<entry key".
type prefEntry struct {
	Key   string `xml:"key,attr"`
	Class string `xml:"class,attr"`
	Value string `xml:",chardata"`
}

func text(key, value string) prefEntry { return prefEntry{key, "class java.lang.String", value} }

// connection describes one enabled connection, number 0.
func connection(host string, port int, certificates ...prefEntry) prefBlock {
	return prefBlock{Version: 1, Name: "cot_streams", Entries: append([]prefEntry{
		{"count", "class java.lang.Integer", "1"},
		text("description0", "SemTak "+host),
		{"enabled0", "class java.lang.Boolean", "true"},
		text("connectString0", fmt.Sprintf("%s:%d:ssl", host, port)),
	}, certificates...)}
}

func marshal(v any) ([]byte, error) {
	data, err := xml.MarshalIndent(v, "", "  ")
	return append([]byte(xml.Header), data...), err
}

func zipped(files []packed, now time.Time) ([]byte, error) {
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, f := range files {
		// Without a time the entry's date would have month 0 and day 0.
		w, err := z.CreateHeader(&zip.FileHeader{Name: f.path, Method: zip.Deflate, Modified: now})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			return nil, err
		}
	}
	err := z.Close()
	return out.Bytes(), err
}

// writePackage writes a new file in the working directory, or none.
func writePackage(file string, data []byte) error {
	err := writeNew(file, data)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists; nothing was written. Move or delete it first", file)
	}
	if err != nil {
		if e := remove(file); e != nil && !errors.Is(e, fs.ErrNotExist) {
			return fmt.Errorf("%w; part of the package, perhaps with the private key, is still in %s, delete it: %w", err, file, e)
		}
	}
	return err
}
