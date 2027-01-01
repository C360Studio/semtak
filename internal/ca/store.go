package ca

import (
	"bytes"
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Files in an authority directory. Each key shares a file with its certificate,
// so replacing a pair is one rename.
const (
	rootFile    = "root.pem"
	issuingFile = "issuing.pem"
	serverFile  = "server.pem"
	trustFile   = "ca.crt" // both authority certificates, no key
)

// Steps whose failure a test cannot cause with a real file system.
var (
	syncFile = (*os.File).Sync
	syncDir  = func(dir string) error {
		d, err := os.Open(dir)
		if err != nil {
			return err
		}
		return errors.Join(d.Sync(), d.Close())
	}
	readFile = os.ReadFile
	remove   = os.Remove
	rename   = os.Rename
)

// create makes an authority in dir and returns its root, issuing and server
// certificates. The rename publishes it: before that a failure leaves nothing
// at dir, and after it the authority is never removed.
func create(dir string, hosts []string, now time.Time) (certs []*x509.Certificate, err error) {
	dir = strings.TrimRight(dir, "/")
	// Made from the text as given: MkdirAll follows links as the system does.
	if parent, _ := filepath.Split(dir); parent != "" {
		if err := os.MkdirAll(parent, 0o700); err != nil {
			return nil, err
		}
	}
	dir, err = resolveNew(dir)
	if err != nil {
		return nil, err
	}
	parent := filepath.Dir(dir)
	staged, err := os.MkdirTemp(parent, ".ca-init-*")
	if err != nil {
		return nil, err
	}
	published := false
	defer func() {
		if !published {
			err = errors.Join(err, os.RemoveAll(staged))
		}
	}()

	root, err := newRoot(now)
	if err != nil {
		return nil, err
	}
	issuing, err := root.newIssuing(now)
	if err != nil {
		return nil, err
	}
	server, err := issuing.newServer(hosts, now)
	if err != nil {
		return nil, err
	}
	for _, file := range []struct {
		name  string
		key   crypto.Signer
		certs []*x509.Certificate
	}{
		{rootFile, root.signer, []*x509.Certificate{root.cert}},
		{issuingFile, issuing.signer, []*x509.Certificate{issuing.cert}},
		{serverFile, server.signer, []*x509.Certificate{server.cert, issuing.cert}},
		{trustFile, nil, []*x509.Certificate{root.cert, issuing.cert}},
	} {
		data, err := encode(file.key, file.certs...)
		if err != nil {
			return nil, err
		}
		if err := writeNew(filepath.Join(staged, file.name), data); err != nil {
			return nil, err
		}
	}
	if err := syncDir(staged); err != nil {
		return nil, err
	}
	// os.Rename refuses an existing directory, even an empty one.
	if err := rename(staged, dir); errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("%s already exists; nothing in it was changed", dir)
	} else if err != nil {
		return nil, err
	}
	published = true
	if err := syncDir(parent); err != nil {
		return nil, fmt.Errorf("%s was created and is complete, but persistence is unconfirmed: a power cut may lose it: %w", dir, err)
	}
	return []*x509.Certificate{root.cert, issuing.cert, server.cert}, nil
}

// exportRoot moves the root certificate and key from the authority in dir to a
// new file, out, and returns the path it wrote. The original is removed only
// once the copy is known to be complete and on disk.
func exportRoot(dir, out string) (string, error) {
	dir, err := resolveDir(dir)
	if err != nil {
		return "", err
	}
	rootPath := filepath.Join(dir, rootFile)
	info, err := os.Lstat(rootPath)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("there is no %s: the root was already exported, or this is not an authority directory", rootPath)
	} else if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		// Removing a link would leave the key it points to.
		return "", fmt.Errorf("%s is not a regular file; nothing was written", rootPath)
	}
	data, err := os.ReadFile(rootPath)
	if err != nil {
		return "", err
	}
	target, err := resolveNew(out)
	if err != nil {
		return "", err
	}
	if err := checkOutside(dir, filepath.Dir(target)); err != nil {
		return "", err
	}

	if err := copyTo(target, data); errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("%s already exists; nothing was written and the root key is still in %s", target, rootPath)
	} else if err != nil {
		return "", fmt.Errorf("the root key is still in %s; %s may hold a partial or complete copy of it: %w", rootPath, target, err)
	}
	if err := remove(rootPath); err != nil {
		return "", fmt.Errorf("%s is a complete copy, but the root key is also still in %s; delete that file: %w", target, rootPath, err)
	}
	return target, nil
}

func copyTo(target string, data []byte) error {
	if err := writeNew(target, data); err != nil {
		return err
	}
	written, err := readFile(target)
	if err != nil {
		return err
	}
	if !bytes.Equal(written, data) {
		return errors.New("the copy differs from the original")
	}
	return syncDir(filepath.Dir(target))
}

// resolveDir returns the absolute path, free of links and "..", of the existing
// directory the system reaches by path. Every path a user gives goes through it
// or resolveNew before package filepath edits it: Clean, Join, Dir and Abs turn
// "link/.." into ".", but the system follows the link first.
func resolveDir(path string) (string, error) {
	if !filepath.IsAbs(path) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		path = wd + "/" + path // not Join, which cleans
	}
	return filepath.EvalSymlinks(path)
}

var plainPath = regexp.MustCompile(`^[A-Za-z0-9/._-]+$`)

// commandLine returns a semtak command for the authority in dir, for a user to
// paste into a shell in any directory, perhaps much later.
func commandLine(dir, command string) string {
	if resolved, err := resolveDir(dir); err == nil {
		dir = resolved
	} else if wd, err := os.Getwd(); err == nil && !filepath.IsAbs(dir) { // such as one not created yet
		dir = wd + "/" + dir // not Join, which cleans
	}
	if !plainPath.MatchString(dir) {
		dir = "'" + strings.ReplaceAll(dir, "'", `'\''`) + "'"
	}
	return "semtak " + command + " -dir " + dir
}

// resolveNew is resolveDir for a path whose last element need not exist. A path
// ending in "/", "." or ".." gives an existing directory, which callers refuse.
func resolveNew(path string) (string, error) {
	parent, name := filepath.Split(path)
	parent, err := resolveDir(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, name), nil
}

// checkOutside returns an error if parent is dir or below it. Both must be
// resolved. It compares files, not names: one directory has several names on a
// disk that ignores case.
func checkOutside(dir, parent string) error {
	authority, err := os.Stat(dir)
	if err != nil {
		return err
	}
	for p := parent; ; p = filepath.Dir(p) {
		info, err := os.Stat(p)
		if err != nil {
			return err
		}
		if os.SameFile(authority, info) {
			return fmt.Errorf("%s is inside the authority directory %s; choose a place outside it", parent, dir)
		}
		if p == filepath.Dir(p) {
			return nil
		}
	}
}

// replaceServer issues a new server key and certificate. The rename is the last
// step that can fail, so a failure leaves the old pair in use.
func replaceServer(dir string, hosts []string, now time.Time) (*x509.Certificate, error) {
	dir, err := resolveDir(dir)
	if err != nil {
		return nil, err
	}
	issuing, err := loadIssuer(filepath.Join(dir, issuingFile))
	if err != nil {
		return nil, err
	}
	server, err := issuing.newServer(hosts, now)
	if err != nil {
		return nil, err
	}
	data, err := encode(server.signer, server.cert, issuing.cert)
	if err != nil {
		return nil, err
	}
	staged, err := os.MkdirTemp(dir, ".server-*")
	if err != nil {
		return nil, err
	}
	// Nothing but an unused key is left if this fails.
	defer os.RemoveAll(staged)
	path := filepath.Join(staged, serverFile)
	if err := writeNew(path, data); err != nil {
		return nil, err
	}
	if err := rename(path, filepath.Join(dir, serverFile)); err != nil {
		return nil, err
	}
	return server.cert, nil
}

// loadIssuer reads an issuer whose key is in a file. A hardware key would need
// its own loader and nothing else.
func loadIssuer(path string) (issuer, error) {
	pair, err := tls.LoadX509KeyPair(path, path)
	if err != nil {
		return issuer{}, fmt.Errorf("load %s: %w", path, err)
	}
	signer, ok := pair.PrivateKey.(crypto.Signer)
	if !ok {
		return issuer{}, fmt.Errorf("load %s: its key cannot sign", path)
	}
	return issuer{pair.Leaf, signer}, nil
}

// encode returns key, unless it is nil, followed by certs, as PEM.
func encode(key crypto.Signer, certs ...*x509.Certificate) ([]byte, error) {
	var out []byte
	if key != nil {
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return nil, err
		}
		out = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	}
	for _, cert := range certs {
		out = append(out, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})...)
	}
	return out, nil
}

// writeNew writes an owner-only file to disk and refuses an existing one.
func writeNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = syncFile(f)
	}
	return errors.Join(err, f.Close())
}
