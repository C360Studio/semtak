package ca

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// spec: tak-stream / Mutual TLS admission
func TestLoadServer(t *testing.T) {
	dir, other := newDir(t), filepath.Join(t.TempDir(), "other") // newDir copies one authority
	if _, err := create(other, nil, testNow); err != nil {
		t.Fatal(err)
	}
	pair, pool, err := LoadServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	if pair.Leaf.Subject.CommonName != "SemTak Server" || pool == nil {
		t.Errorf("loaded %q and pool %v", pair.Leaf.Subject.CommonName, pool)
	}

	read := func(dir, file string) []byte {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	server, trust := read(dir, "server.pem"), read(dir, "ca.crt")
	lastBlock := func(data []byte) int { return bytes.LastIndex(data, []byte("-----BEGIN")) }
	foreign := read(other, "server.pem")
	// One block that cannot be read, which crypto/tls and crypto/x509 skip.
	spoilLast := func(data []byte) []byte {
		i := lastBlock(data)
		return append(bytes.Clone(data[:i]), bytes.Replace(data[i:], []byte("-----BEGIN CERT"), []byte("-----BEGIN XERT"), 1)...)
	}
	for name, tc := range map[string]struct {
		file string
		data []byte // nil: no such file
	}{
		"no server file":               {"server.pem", nil},
		"no issuing in server file":    {"server.pem", spoilLast(server)},
		"another authority's server":   {"server.pem", foreign},
		"another authority's issuing":  {"server.pem", append(bytes.Clone(server[:lastBlock(server)]), foreign[lastBlock(foreign):]...)},
		"no trust file":                {"ca.crt", nil},
		"only the root is readable":    {"ca.crt", spoilLast(trust)},
		"another authority's trust":    {"ca.crt", read(other, "ca.crt")},
		"no certificate in trust file": {"ca.crt", []byte("x")},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, tc.file)
			good := read(dir, tc.file)
			defer write(t, path, good)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if tc.data != nil {
				write(t, path, tc.data)
			}
			// Another authority's server pair is sound; what fails is the match.
			want := tc.file
			if name == "another authority's server" {
				want = "ca.crt"
			}
			if _, _, err := LoadServer(dir); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("LoadServer = %v, want an error naming %s", err, want)
			}
		})
	}
	if err := os.Remove(filepath.Join(dir, "server.pem")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadServer(dir); err == nil || strings.Contains(err.Error(), "ca init") {
		t.Errorf("LoadServer = %v, want an error without 'ca init', which refuses a directory that exists", err)
	}
	if _, _, err := LoadServer(filepath.Join(dir, "absent")); err == nil || !strings.Contains(err.Error(), "absent") {
		t.Errorf("LoadServer of no directory = %v, want it named", err)
	}
}

// The command must work when pasted into a shell in another directory.
//
// spec: host-runtime / TAK listener by default
func TestMissingAuthorityCommand(t *testing.T) {
	t.Chdir(t.TempDir())
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]string{
		".semtak/ca": "semtak ca init -host <address> -dir " + wd + "/.semtak/ca",
		"/srv/my ca": "semtak ca init -host <address> -dir '/srv/my ca'",
	} {
		if _, _, err := LoadServer(dir); err == nil || !strings.HasSuffix(err.Error(), "\n  "+want) {
			t.Errorf("LoadServer(%q) = %v, want it to end with %q", dir, err, want)
		}
	}
}
