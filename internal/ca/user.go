package ca

import (
	"bytes"
	"cmp"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

// Each client certificate has its own directory in an authority directory:
// users/<name in lower case>/<name>/<serial in hex>. The certificate in it is
// the only record of the user, the serial and the end date. Hidden entries,
// such as a staging directory or those macOS adds, are ignored at every level.
const (
	usersDir      = "users"
	recordFile    = "cert.pem"
	cancelledFile = "cancelled.pem" // recordFile, renamed by a cancel
	trustStore    = "truststore.p12"
)

// The password TAK users expect. It protects nothing.
const p12Password = "atakatak"

// The legacy algorithms docs/protocol/tls-and-pkcs12.md records as what TAK
// clients expect.
var p12 = pkcs12.LegacyRC2.WithIterations(2048)

// ErrCancelled is what CheckClient returns for a cancelled certificate.
var ErrCancelled = errors.New("the certificate is cancelled")

var userName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// checkName refuses a name that is not safe as a file name on any client or too
// long for a certificate.
func checkName(name string) error {
	if !userName.MatchString(name) {
		return fmt.Errorf("%q is not a user name: use 1 to 64 letters, digits, dots, hyphens and underscores, starting with a letter or digit", name)
	}
	return nil
}

// CheckClient returns nil if cert is recorded in the authority at dir and not
// cancelled, ErrCancelled if it is cancelled, and another error if it cannot
// tell. It reads the record on every call, so it sees a cancel made by another
// process. cert must already be verified against the authority.
func CheckClient(dir string, cert *x509.Certificate) error {
	name := cert.Subject.CommonName
	if err := checkName(name); err != nil {
		return err
	}
	dir, err := resolveDir(dir)
	if err != nil {
		return err
	}
	home, err := userHome(dir, name)
	if err != nil {
		return err
	}
	path := filepath.Join(home, serialName(cert))
	recorded, cancelled, err := readRecord(path)
	if cancelled {
		return ErrCancelled
	}
	if err != nil {
		return err
	}
	if !recorded.Equal(cert) {
		return fmt.Errorf("the certificate recorded in %s is a different one", path)
	}
	return nil
}

func serialName(cert *x509.Certificate) string { return fmt.Sprintf("%x", cert.SerialNumber) }

// issueClient issues a certificate to name, a new user or, for a renewal, an
// existing one, and returns the directory holding its files. One rename
// publishes it, and for a new user that rename is also what refuses a name
// already taken in any spelling.
func issueClient(dir, name string, renew, asPEM bool, now time.Time) (string, *x509.Certificate, error) {
	dir, err := resolveDir(dir)
	if err != nil {
		return "", nil, err
	}
	users := filepath.Join(dir, usersDir)
	var home string
	if renew {
		if home, err = userHome(dir, name); err != nil {
			return "", nil, err
		}
	}
	issuing, err := loadIssuer(filepath.Join(dir, issuingFile))
	if err != nil {
		return "", nil, err
	}
	authorities, err := readAuthorities(filepath.Join(dir, trustFile), issuing.cert)
	if err != nil {
		return "", nil, err
	}
	client, err := issuing.newClient(name, now)
	if err != nil {
		return "", nil, err
	}
	files, err := clientFiles(name, client, authorities, asPEM)
	if err != nil {
		return "", nil, err
	}

	if err := os.Mkdir(users, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", nil, err
	}
	if err := syncDir(dir); err != nil {
		return "", nil, err
	}
	staged, err := os.MkdirTemp(users, ".new-*")
	if err != nil {
		return "", nil, err
	}
	// Nothing but an unused key is left if this fails.
	defer os.RemoveAll(staged)
	serial := serialName(client.cert)
	if err := stageFiles(staged, name, serial, files); err != nil {
		return "", nil, err
	}

	from, to, parent := staged, filepath.Join(users, strings.ToLower(name)), users
	path := filepath.Join(to, name, serial)
	if renew {
		from, to, parent = filepath.Join(staged, name, serial), filepath.Join(home, serial), home
		path = to
	}
	if err := rename(from, to); errors.Is(err, fs.ErrExist) {
		return "", nil, fmt.Errorf("a user %q already exists, perhaps with other capitals; nothing was changed. To give an existing user a new certificate, type the name as 'semtak user list' shows it:\n  %s", name, commandLine(dir, "user renew <name>"))
	} else if err != nil {
		return "", nil, err
	}
	if err := syncDir(parent); err != nil {
		return "", nil, fmt.Errorf("the certificate exists and is complete in %s, but a power cut may lose it: %w", path, err)
	}
	return path, client.cert, nil
}

// clientFiles returns the files of a client certificate by name.
func clientFiles(name string, client issuer, authorities []*x509.Certificate, asPEM bool) (map[string][]byte, error) {
	record, err := encode(nil, client.cert)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{recordFile: record}
	if asPEM {
		if files["key.pem"], err = encode(client.signer); err != nil {
			return nil, err
		}
		files["ca.pem"], err = encode(nil, authorities...)
		return files, err
	}
	if files[identityFile(name)], err = p12.Encode(client.signer, client.cert, nil, p12Password); err != nil {
		return nil, err
	}
	files[trustStore], err = p12.EncodeTrustStore(authorities, p12Password)
	return files, err
}

// identityFile has a prefix so that no user name gives trustStore.
func identityFile(name string) string { return "client-" + name + ".p12" }

// stageFiles writes files to staged/name/serial and syncs every level.
func stageFiles(staged, name, serial string, files map[string][]byte) error {
	path := filepath.Join(staged, name, serial)
	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}
	for file, data := range files {
		if err := writeNew(filepath.Join(path, file), data); err != nil {
			return err
		}
	}
	return errors.Join(syncDir(path), syncDir(filepath.Dir(path)), syncDir(staged))
}

// cancelClient cancels every certificate of name, or only the one with serial
// unless that is empty, and returns the serials that are cancelled and on disk.
// It tries each one, whatever happens to the others.
func cancelClient(dir, name, serial string) (done []string, err error) {
	dir, err = resolveDir(dir)
	if err != nil {
		return nil, err
	}
	home, err := userHome(dir, name)
	if err != nil {
		return nil, err
	}
	serials, err := visible(home)
	if err != nil {
		return nil, err
	}
	if serial != "" {
		if !slices.Contains(serials, serial) {
			return nil, fmt.Errorf("%s has no certificate with serial %q; nothing was changed", name, serial)
		}
		serials = []string{serial}
	}
	if len(serials) == 0 {
		return nil, fmt.Errorf("%s has no certificate", name)
	}
	for _, s := range serials {
		if e := cancelRecord(filepath.Join(home, s)); e != nil {
			err = errors.Join(err, fmt.Errorf("serial %s %w", s, e))
		} else {
			done = append(done, s)
		}
	}
	return done, err
}

// cancelRecord needs no readable certificate, so it works on a damaged record.
func cancelRecord(path string) error {
	cancelled := filepath.Join(path, cancelledFile)
	if err := rename(filepath.Join(path, recordFile), cancelled); err != nil {
		if _, statErr := os.Lstat(cancelled); !errors.Is(err, fs.ErrNotExist) || statErr != nil {
			return fmt.Errorf("is NOT cancelled: %w", err)
		}
	}
	// Also for one already cancelled: an earlier run may have failed here.
	if err := syncDir(path); err != nil {
		return fmt.Errorf("is cancelled, but a power cut may undo it; run the command again: %w", err)
	}
	return nil
}

// clientRecord is one issued certificate.
type clientRecord struct {
	cert      *x509.Certificate
	cancelled bool
}

// listClients returns the certificates of every user, by user and then by
// descending start date and serial. Start dates have whole seconds and serials
// are random, so the order of two issued in one second says nothing about which
// came last. The error names what could not be read; the rest is still returned.
func listClients(dir string) (records []clientRecord, err error) {
	dir, err = resolveDir(dir)
	if err != nil {
		return nil, err
	}
	users := filepath.Join(dir, usersDir)
	keys, err := visible(users)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	for _, key := range keys {
		names, e := visible(filepath.Join(users, key))
		err = errors.Join(err, e)
		for _, name := range names {
			own, e := userRecords(filepath.Join(users, key, name), name)
			err = errors.Join(err, e)
			records = append(records, own...)
		}
	}
	return records, err
}

// userRecords is listClients for the one user kept in home.
func userRecords(home, name string) (own []clientRecord, err error) {
	serials, err := visible(home)
	for _, serial := range serials {
		path := filepath.Join(home, serial)
		cert, cancelled, e := readRecord(path)
		if e == nil && (cert.Subject.CommonName != name || serialName(cert) != serial) {
			e = fmt.Errorf("the certificate in %s belongs elsewhere: user %q, serial %x", path, cert.Subject.CommonName, cert.SerialNumber)
		}
		if e != nil {
			err = errors.Join(err, e)
			continue
		}
		own = append(own, clientRecord{cert, cancelled})
	}
	slices.SortFunc(own, func(a, b clientRecord) int {
		return cmp.Or(b.cert.NotBefore.Compare(a.cert.NotBefore), b.cert.SerialNumber.Cmp(a.cert.SerialNumber))
	})
	return own, err
}

// userHome returns the directory of an existing user. It compares the spelling
// itself, because a disk that ignores case would find the user under any.
func userHome(dir, name string) (string, error) {
	parent := filepath.Join(dir, usersDir, strings.ToLower(name))
	names, err := visible(parent)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if slices.Contains(names, name) {
		return filepath.Join(parent, name), nil
	}
	if len(names) > 0 {
		return "", fmt.Errorf("there is no user %q, but there is %q", name, names[0])
	}
	return "", fmt.Errorf("there is no user %q", name)
}

// visible returns the names in dir that do not start with a dot, sorted.
func visible(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// readRecord reads the certificate kept in path. cancelled is right even when
// the certificate cannot be read, and wins over a recordFile that a partial
// restore put back.
func readRecord(path string) (cert *x509.Certificate, cancelled bool, err error) {
	file := recordFile
	if _, err := os.Lstat(filepath.Join(path, cancelledFile)); err == nil {
		file, cancelled = cancelledFile, true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, false, err
	}
	certs, err := readCerts(filepath.Join(path, file))
	if err != nil {
		return nil, cancelled, err
	}
	if len(certs) != 1 {
		return nil, cancelled, fmt.Errorf("%s is damaged: it holds %d certificates, not one", filepath.Join(path, file), len(certs))
	}
	return certs[0], cancelled, nil
}

// readAuthorities reads the root and the issuing certificate, and refuses a
// file that holds anything but the issuer and its root. A client trusts only
// what it is given, and ATAK needs both.
func readAuthorities(path string, issuing *x509.Certificate) ([]*x509.Certificate, error) {
	certs, err := readCerts(path)
	if err != nil {
		return nil, err
	}
	if len(certs) != 2 || !certs[1].Equal(issuing) {
		return nil, fmt.Errorf("%s does not hold exactly the root and the issuing certificate of this authority", path)
	}
	if err := issuing.CheckSignatureFrom(certs[0]); err != nil {
		return nil, fmt.Errorf("the first certificate in %s is not this authority's root: %w", path, err)
	}
	return certs, nil
}

// readCerts reads a file of certificates that encode wrote; the caller checks
// how many there are. Package pem skips what it cannot read, so a file that
// differs from its own certificates encoded again is damaged.
func readCerts(path string) ([]*x509.Certificate, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var certs []*x509.Certificate
	for block, rest := pem.Decode(data); block != nil; block, rest = pem.Decode(rest) {
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("%s is damaged: %w", path, err)
		}
		certs = append(certs, cert)
	}
	again, err := encode(nil, certs...)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(again, data) {
		return nil, fmt.Errorf("%s is damaged: it does not hold certificates and nothing else", path)
	}
	return certs, nil
}
