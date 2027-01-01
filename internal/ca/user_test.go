package ca

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

// add issues a certificate to a new user in the tests' authority.
func add(t *testing.T, dir, name string, asPEM bool) (string, *x509.Certificate) {
	t.Helper()
	path, cert, err := issueClient(dir, name, false, asPEM, testNow)
	if err != nil {
		t.Fatal(err)
	}
	return path, cert
}

func renew(t *testing.T, dir, name string) (string, *x509.Certificate) {
	t.Helper()
	path, cert, err := issueClient(dir, name, true, true, testNow)
	if err != nil {
		t.Fatal(err)
	}
	return path, cert
}

// record puts a certificate with a chosen serial and issue time in the
// authority, without the cost of a new key.
func record(t *testing.T, dir, name string, serial int64, now time.Time) *x509.Certificate {
	t.Helper()
	issuing, err := loadIssuer(filepath.Join(dir, "issuing.pem"))
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{Subject: pkix.Name{CommonName: name}, SerialNumber: big.NewInt(serial)}
	cert, err := issuing.issue(template, issuing.signer.Public(), 730, now)
	if err != nil {
		t.Fatal(err)
	}
	data, err := encode(nil, cert)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "users", strings.ToLower(name), name, fmt.Sprintf("%x", serial))
	write(t, filepath.Join(path, "cert.pem"), data)
	return cert
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func verifyClient(cert *x509.Certificate, usage x509.ExtKeyUsage, authorities []*x509.Certificate) error {
	pool := x509.NewCertPool()
	for _, a := range authorities {
		pool.AddCert(a)
	}
	_, err := cert.Verify(x509.VerifyOptions{Roots: pool, CurrentTime: testNow, KeyUsages: []x509.ExtKeyUsage{usage}})
	return err
}

// spec: certificate-authority / Client certificate issue
func TestClientProfile(t *testing.T) {
	_, issuing := newAuthority(t, testNow)
	client, err := issuing.newClient("alice", testNow)
	if err != nil {
		t.Fatal(err)
	}
	c := client.cert
	if key, ok := c.PublicKey.(*rsa.PublicKey); !ok || key.N.BitLen() != 2048 || c.SignatureAlgorithm != x509.SHA256WithRSA {
		t.Errorf("key %T, signature %v", c.PublicKey, c.SignatureAlgorithm)
	}
	if c.Subject.String() != "CN=alice" || c.IsCA || !c.BasicConstraintsValid {
		t.Errorf("subject %s, CA %v", c.Subject, c.IsCA)
	}
	if !c.NotBefore.Equal(day(2027, 1, 14)) || !c.NotAfter.Equal(day(2029, 1, 14)) {
		t.Errorf("valid %v to %v", c.NotBefore, c.NotAfter)
	}
	if c.KeyUsage != x509.KeyUsageDigitalSignature|x509.KeyUsageKeyEncipherment || !slices.Equal(c.ExtKeyUsage, []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}) {
		t.Errorf("usage %b, extended %v", c.KeyUsage, c.ExtKeyUsage)
	}

	end := issuing.cert.NotAfter
	late, err := issuing.newClient("alice", end.Add(-100*24*time.Hour))
	if err != nil || !late.cert.NotAfter.Equal(end) {
		t.Errorf("issued with 100 days left: err %v", err)
	}
	if _, err := issuing.newClient("alice", end); err == nil {
		t.Error("an ended authority issued a certificate")
	}
}

// spec: certificate-authority / TAK client files
// spec: certificate-authority / Client certificate issue
// spec: certificate-authority / Client certificate storage
func TestAddTAKFiles(t *testing.T) {
	dir := newDir(t)
	authorities := certsIn(t, filepath.Join(dir, "ca.crt"))
	for _, name := range []string{"Alice", "truststore"} {
		path, cert := add(t, dir, name, false)
		if want := filepath.Join("users", strings.ToLower(name), name, fmt.Sprintf("%x", cert.SerialNumber)); !strings.HasSuffix(path, want) {
			t.Errorf("path %s, want it to end in %s", path, want)
		}
		checkModes(t, filepath.Join(dir, "users"))
		checkFiles(t, path, "cert.pem", "client-"+name+".p12", "truststore.p12")

		identity, err := os.ReadFile(filepath.Join(path, "client-"+name+".p12"))
		if err != nil {
			t.Fatal(err)
		}
		key, leaf, others, err := pkcs12.DecodeChain(identity, "atakatak")
		if err != nil {
			t.Fatal(err)
		}
		if len(others) != 0 || !leaf.Equal(cert) || leaf.Subject.CommonName != name {
			t.Errorf("%s: identity holds %s and %d more certificates", name, leaf.Subject, len(others))
		}
		if !key.(*rsa.PrivateKey).PublicKey.Equal(leaf.PublicKey) {
			t.Errorf("%s: the key is not the certificate's", name)
		}
		store, err := os.ReadFile(filepath.Join(path, "truststore.p12"))
		if err != nil {
			t.Fatal(err)
		}
		trusted, err := pkcs12.DecodeTrustStore(store, "atakatak")
		if err != nil || len(trusted) != 2 || !trusted[0].Equal(authorities[0]) || !trusted[1].Equal(authorities[1]) {
			t.Fatalf("%s: trust store holds %d certificates, err %v", name, len(trusted), err)
		}
		if err := verifyClient(leaf, x509.ExtKeyUsageClientAuth, trusted); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if err := verifyClient(leaf, x509.ExtKeyUsageServerAuth, trusted); err == nil {
			t.Errorf("%s: verified as a server", name)
		}
		checkAlgorithms(t, identity, true)
		checkAlgorithms(t, store, false)
	}
}

// spec: certificate-authority / TAK client files
func TestIdentityFileNeverIsTheTrustStore(t *testing.T) {
	path, _ := add(t, newDir(t), "TrustStore", false)
	checkFiles(t, path, "cert.pem", "client-TrustStore.p12", "truststore.p12")
}

// checkAlgorithms looks for the DER of the object identifiers and of the
// iteration count, which a PKCS#12 file keeps unencrypted.
func checkAlgorithms(t *testing.T, file []byte, hasKey bool) {
	t.Helper()
	pbe := []byte{0x06, 0x0a, 0x2a, 0x86, 0x48, 0x86, 0xf7, 0x0d, 0x01, 0x0c, 0x01} // 1.2.840.113549.1.12.1
	rounds := 2                                                                     // the certificates and the MAC
	if hasKey {
		rounds = 3
	}
	for _, tt := range []struct {
		name string
		der  []byte
		want int
	}{
		{"40-bit RC2", append(slices.Clone(pbe), 6), 1},
		{"3-key 3DES", append(slices.Clone(pbe), 3), rounds - 2},
		{"SHA-1", []byte{0x06, 0x05, 0x2b, 0x0e, 0x03, 0x02, 0x1a}, 1},
		{"2048 rounds", []byte{0x02, 0x02, 0x08, 0x00}, rounds},
	} {
		if got := bytes.Count(file, tt.der); got != tt.want {
			t.Errorf("%s appears %d times, want %d", tt.name, got, tt.want)
		}
	}
}

func checkModes(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		want := fs.FileMode(0o600)
		if d.IsDir() {
			want = 0o700 | fs.ModeDir
		}
		if err == nil && info.Mode() != want {
			t.Errorf("%s: mode %v, want %v", path, info.Mode(), want)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func checkFiles(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s holds %q, want %q", dir, got, want)
	}
}

// spec: certificate-authority / PEM client files
func TestAddPEMFiles(t *testing.T) {
	dir := newDir(t)
	path, _ := add(t, dir, "bbops", true)
	checkModes(t, filepath.Join(dir, "users"))
	checkFiles(t, path, "cert.pem", "key.pem", "ca.pem")

	pair, err := tls.LoadX509KeyPair(filepath.Join(path, "cert.pem"), filepath.Join(path, "key.pem"))
	if err != nil {
		t.Fatal(err)
	}
	serverPair, err := tls.LoadX509KeyPair(filepath.Join(dir, "server.pem"), filepath.Join(dir, "server.pem"))
	if err != nil {
		t.Fatal(err)
	}
	pool := func(file string) *x509.CertPool {
		pool := x509.NewCertPool()
		for _, c := range certsIn(t, file) {
			pool.AddCert(c)
		}
		return pool
	}
	clock := func() time.Time { return testNow }
	clientEnd, serverEnd := net.Pipe()
	defer clientEnd.Close()
	defer serverEnd.Close()
	client := tls.Client(clientEnd, &tls.Config{
		Certificates: []tls.Certificate{pair}, RootCAs: pool(filepath.Join(path, "ca.pem")), ServerName: "localhost", Time: clock,
	})
	server := tls.Server(serverEnd, &tls.Config{
		Certificates: []tls.Certificate{serverPair}, ClientCAs: pool(filepath.Join(dir, "ca.crt")), ClientAuth: tls.RequireAndVerifyClientCert, Time: clock,
		SessionTicketsDisabled: true, // or the server would write with nobody reading the pipe
	})
	ended := make(chan error, 1)
	go func() { ended <- client.HandshakeContext(t.Context()) }()
	if err := server.HandshakeContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-ended; err != nil {
		t.Fatal(err)
	}
	if got := server.ConnectionState().PeerCertificates[0].Subject.CommonName; got != "bbops" {
		t.Errorf("the server sees %q", got)
	}
}

// spec: certificate-authority / Client certificate issue
// spec: certificate-authority / Client certificate renewal
// spec: certificate-authority / Client certificate cancellation
func TestUserSpelling(t *testing.T) {
	dir := newDir(t)
	add(t, dir, "Alice", true)
	before := snapshot(t, dir)
	for _, name := range []string{"Alice", "alice", "ALICE"} {
		if _, _, err := issueClient(dir, name, false, true, testNow); err == nil || !strings.Contains(err.Error(), "already exists") {
			t.Errorf("add %s: %v", name, err)
		}
		sameFiles(t, dir, before)
	}
	for _, name := range []string{"alice", "bob"} {
		if _, _, err := issueClient(dir, name, true, true, testNow); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("no user %q", name)) {
			t.Errorf("renew %s: %v", name, err)
		}
		if _, err := cancelClient(dir, name, ""); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("no user %q", name)) {
			t.Errorf("cancel %s: %v", name, err)
		}
		sameFiles(t, dir, before)
	}
}

// spec: certificate-authority / Client certificate issue
func TestAddTwoSpellingsAtOnce(t *testing.T) {
	dir := newDir(t)
	names := []string{"Alice", "alice", "ALICE"}
	errs := make([]error, len(names))
	// Every run reaches the rename before any goes through it.
	var ready sync.WaitGroup
	ready.Add(len(names))
	swap(t, &rename, func(from, to string) error {
		ready.Done()
		ready.Wait()
		return os.Rename(from, to)
	})
	var all sync.WaitGroup
	for i, name := range names {
		all.Go(func() { _, _, errs[i] = issueClient(dir, name, false, true, testNow) })
	}
	all.Wait()

	records, err := listClients(dir)
	if err != nil || len(records) != 1 {
		t.Fatalf("%d certificates, err %v; want 1", len(records), err)
	}
	winner := records[0].cert
	for i, name := range names {
		if won := name == winner.Subject.CommonName; won != (errs[i] == nil) {
			t.Errorf("%s: %v, but the user is %s", name, errs[i], winner.Subject.CommonName)
		}
	}
	if err := CheckClient(dir, winner); err != nil {
		t.Error(err)
	}
	checkFiles(t, filepath.Join(dir, "users"), "alice")
	checkFiles(t, filepath.Join(dir, "users", "alice"), winner.Subject.CommonName)
}

// spec: certificate-authority / Client certificate renewal
func TestRenew(t *testing.T) {
	dir := newDir(t)
	first, old := add(t, dir, "alice", false)
	before := snapshot(t, first)
	second, fresh := renew(t, dir, "alice")
	sameFiles(t, first, before)
	if filepath.Dir(first) != filepath.Dir(second) || old.SerialNumber.Cmp(fresh.SerialNumber) == 0 || bytes.Equal(old.RawSubjectPublicKeyInfo, fresh.RawSubjectPublicKeyInfo) {
		t.Errorf("%s and %s are not two certificates of one user", first, second)
	}
	for _, cert := range []*x509.Certificate{old, fresh} {
		if err := CheckClient(dir, cert); err != nil {
			t.Error(err)
		}
	}
	checkFiles(t, filepath.Join(dir, "users"), "alice") // no staging directory
}

// spec: certificate-authority / Client certificate storage
func TestIssueFailsBeforePublication(t *testing.T) {
	dir := newDir(t)
	add(t, dir, "alice", true)
	before := snapshot(t, dir)
	for name, inject := range map[string]func(*testing.T){
		"file sync": func(t *testing.T) { swap(t, &syncFile, func(*os.File) error { return errDisk }) },
		"staged directory sync": func(t *testing.T) {
			swap(t, &syncDir, func(d string) error {
				if strings.Contains(d, ".new-") {
					return errDisk
				}
				return nil
			})
		},
		"authority directory sync": func(t *testing.T) { swap(t, &syncDir, func(string) error { return errDisk }) },
		"rename":                   func(t *testing.T) { swap(t, &rename, func(string, string) error { return errDisk }) },
	} {
		t.Run(name, func(t *testing.T) {
			inject(t)
			if _, _, err := issueClient(dir, "bob", false, true, testNow); !errors.Is(err, errDisk) {
				t.Errorf("add: %v", err)
			}
			if _, _, err := issueClient(dir, "alice", true, true, testNow); !errors.Is(err, errDisk) {
				t.Errorf("renew: %v", err)
			}
			sameFiles(t, dir, before)
		})
	}
}

// spec: certificate-authority / Client certificate storage
func TestIssueSyncFailsAfterPublication(t *testing.T) {
	dir, err := filepath.EvalSymlinks(newDir(t))
	if err != nil {
		t.Fatal(err)
	}
	users := filepath.Join(dir, "users")
	for i, parent := range []string{users, filepath.Join(users, "alice", "alice")} {
		realSync := syncDir
		swap(t, &syncDir, func(d string) error {
			if d == parent {
				return errDisk
			}
			return realSync(d)
		})
		_, _, err := issueClient(dir, "alice", i == 1, true, testNow)
		if !errors.Is(err, errDisk) || !strings.Contains(err.Error(), "exists and is complete") || !strings.Contains(err.Error(), "power cut") {
			t.Errorf("got %v", err)
		}
		records, err := listClients(dir)
		if err != nil || len(records) != i+1 {
			t.Errorf("%d certificates, err %v; want %d", len(records), err, i+1)
		}
		for _, r := range records {
			if err := CheckClient(dir, r.cert); err != nil {
				t.Error(err)
			}
		}
		syncDir = realSync
	}
}

// The system follows the link before "..", so the authority is the far one.
//
// spec: certificate-authority / Client certificate storage
func TestUserPathThroughLink(t *testing.T) {
	near, far := newDir(t), newDir(t)
	below := filepath.Join(filepath.Dir(far), "below")
	if err := os.Mkdir(below, 0o700); err != nil {
		t.Fatal(err)
	}
	away := filepath.Join(filepath.Dir(near), "away")
	if err := os.Symlink(below, away); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, near)
	dir := away + "/../ca"
	_, cert := add(t, dir, "alice", true)
	sameFiles(t, near, before)
	for _, d := range []string{dir, far} {
		if records, err := listClients(d); err != nil || len(records) != 1 {
			t.Errorf("%s: %d certificates, err %v", d, len(records), err)
		}
		if err := CheckClient(d, cert); err != nil {
			t.Error(err)
		}
	}
	if _, err := cancelClient(dir, "alice", ""); err != nil {
		t.Error(err)
	}
	if err := CheckClient(far, cert); !errors.Is(err, ErrCancelled) {
		t.Errorf("after a cancel: %v", err)
	}
}

// spec: certificate-authority / User list
func TestListOrder(t *testing.T) {
	dir := newDir(t)
	// As text, "ff" sorts after "100"; as numbers, 0x100 is the higher.
	record(t, dir, "Zoe", 0xff, testNow)
	record(t, dir, "Zoe", 0x100, testNow)
	record(t, dir, "Zoe", 0x1, testNow.Add(time.Second))
	record(t, dir, "Zoe", 0xfff, testNow.Add(-time.Second))
	record(t, dir, "adam", 0x5, testNow)
	for _, hidden := range []string{"users/.new-1/bob/7/cert.pem", "users/.DS_Store", "users/zoe/.DS_Store", "users/zoe/Zoe/.DS_Store"} {
		write(t, filepath.Join(dir, hidden), []byte("x"))
	}
	records, err := listClients(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range records {
		got = append(got, fmt.Sprintf("%s %x", r.cert.Subject.CommonName, r.cert.SerialNumber))
	}
	if want := []string{"adam 5", "Zoe 1", "Zoe 100", "Zoe ff", "Zoe fff"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// spec: certificate-authority / User list
func TestListDamagedRecord(t *testing.T) {
	dir := newDir(t)
	record(t, dir, "alice", 1, testNow)
	record(t, dir, "bob", 2, testNow)
	record(t, dir, "carol", 3, testNow)
	users := filepath.Join(dir, "users")
	damaged := filepath.Join(users, "bob", "bob", "2", "cert.pem")
	write(t, damaged, []byte("x"))
	// A valid certificate in another's place is as bad.
	moved := filepath.Join(users, "carol", "carol", "4")
	if err := os.Rename(filepath.Join(users, "carol", "carol", "3"), moved); err != nil {
		t.Fatal(err)
	}
	records, err := listClients(dir)
	if len(records) != 1 || records[0].cert.Subject.CommonName != "alice" {
		t.Errorf("%d certificates shown, want alice's", len(records))
	}
	for _, path := range []string{damaged, moved} {
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("%v does not name %s", err, path)
		}
	}

	dir = newDir(t)
	record(t, dir, "alice", 1, testNow)
	record(t, dir, "bob", 2, testNow)
	file := filepath.Join(dir, "users", "bob", "bob", "2", "cert.pem")
	good, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for what, damage := range damagedPEM(good) {
		write(t, file, damage)
		code, out, errOut := runUser("list", "-dir", dir)
		if code != 1 || !strings.Contains(out, "alice") || strings.Contains(out, "bob") || !strings.Contains(errOut, file) {
			t.Errorf("%s: exit %d: %s%s", what, code, out, errOut)
		}
	}
}

// ATAK builds the chain from its trust store alone, so both authority
// certificates must reach the client.
//
// spec: certificate-authority / TAK client files
// spec: certificate-authority / PEM client files
// spec: certificate-authority / Client certificate storage
func TestIssueRefusesDamagedAuthority(t *testing.T) {
	dir := newDir(t)
	record(t, dir, "alice", 1, testNow)
	file := filepath.Join(dir, "ca.crt")
	good, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	authorities := certsIn(t, file)
	otherRoot, otherIssuing := newAuthority(t, testNow)
	join := func(certs ...*x509.Certificate) []byte {
		data, err := encode(nil, certs...)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	bad := damagedPEM(good)
	bad["root only"] = join(authorities[0])
	bad["issuing only"] = join(authorities[1])
	bad["one more"] = join(authorities[0], authorities[1], otherRoot.cert)
	bad["another root"] = join(otherRoot.cert, authorities[1])
	bad["another issuing authority"] = join(authorities[0], otherIssuing.cert)
	bad["another authority"] = join(otherRoot.cert, otherIssuing.cert)
	bad["issuing twice"] = join(authorities[1], authorities[1])
	for what, data := range bad {
		write(t, file, data)
		before := snapshot(t, dir)
		for _, asPEM := range []bool{false, true} {
			for name, renew := range map[string]bool{"bob": false, "alice": true} {
				if _, _, err := issueClient(dir, name, renew, asPEM, testNow); err == nil || !strings.Contains(err.Error(), "ca.crt") {
					t.Errorf("%s: renewal %v, PEM %v: %v, want an error naming ca.crt", what, renew, asPEM, err)
				}
			}
		}
		sameFiles(t, dir, before)
	}
}

// spec: certificate-authority / Client certificate cancellation
// spec: certificate-authority / Client certificate check
// spec: certificate-authority / Client certificate renewal
func TestCancel(t *testing.T) {
	dir := newDir(t)
	phone, tablet := record(t, dir, "Alice", 0xa1, testNow), record(t, dir, "Alice", 0xa2, testNow)
	bob := record(t, dir, "bob", 0xb1, testNow)
	check := func(step string, want map[*x509.Certificate]error) {
		t.Helper()
		for cert, want := range want {
			if got := CheckClient(dir, cert); !errors.Is(got, want) {
				t.Errorf("%s: serial %x: %v, want %v", step, cert.SerialNumber, got, want)
			}
		}
	}
	check("before", map[*x509.Certificate]error{phone: nil, tablet: nil, bob: nil})

	before := snapshot(t, dir)
	if _, err := cancelClient(dir, "Alice", "b1"); err == nil || !strings.Contains(err.Error(), "b1") {
		t.Errorf("another user's serial: %v", err)
	}
	sameFiles(t, dir, before)

	if done, err := cancelClient(dir, "Alice", "a1"); err != nil || !slices.Equal(done, []string{"a1"}) {
		t.Errorf("one: %q, %v", done, err)
	}
	check("one", map[*x509.Certificate]error{phone: ErrCancelled, tablet: nil, bob: nil})

	for range 2 { // the second finds nothing left to do
		if done, err := cancelClient(dir, "Alice", ""); err != nil || !slices.Equal(done, []string{"a1", "a2"}) {
			t.Errorf("all: %q, %v", done, err)
		}
		check("all", map[*x509.Certificate]error{phone: ErrCancelled, tablet: ErrCancelled, bob: nil})
	}

	_, fresh := renew(t, dir, "Alice")
	check("renewed", map[*x509.Certificate]error{phone: ErrCancelled, tablet: ErrCancelled, fresh: nil})
	records, err := listClients(dir)
	if err != nil || len(records) != 4 {
		t.Fatalf("%d certificates, err %v", len(records), err)
	}
	for _, r := range records {
		if want := r.cert.Equal(phone) || r.cert.Equal(tablet); r.cancelled != want {
			t.Errorf("serial %x listed as cancelled %v", r.cert.SerialNumber, r.cancelled)
		}
	}
}

// spec: certificate-authority / Client certificate cancellation
func TestCancelDamagedRecord(t *testing.T) {
	dir := newDir(t)
	cert := record(t, dir, "alice", 1, testNow)
	path := filepath.Join(dir, "users", "alice", "alice", "1")
	write(t, filepath.Join(path, "cert.pem"), []byte("x"))
	if _, err := cancelClient(dir, "alice", ""); err != nil {
		t.Error(err)
	}
	if err := CheckClient(dir, cert); !errors.Is(err, ErrCancelled) {
		t.Errorf("got %v", err)
	}

	if err := os.Remove(filepath.Join(path, "cancelled.pem")); err != nil {
		t.Fatal(err)
	}
	if done, err := cancelClient(dir, "alice", ""); err == nil || len(done) != 0 || !strings.Contains(err.Error(), "NOT cancelled") {
		t.Errorf("no record at all: %q, %v", done, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := cancelClient(dir, "alice", ""); err == nil {
		t.Error("cancelling a user with no certificate reported success")
	}
}

// spec: certificate-authority / Client certificate cancellation
func TestCancelFails(t *testing.T) {
	dir := newDir(t)
	first, second := record(t, dir, "alice", 1, testNow), record(t, dir, "alice", 2, testNow)

	realRename, realSync := rename, syncDir
	swap(t, &rename, func(from, to string) error {
		if strings.Contains(from, "/alice/1/") {
			return errDisk
		}
		return realRename(from, to)
	})
	done, err := cancelClient(dir, "alice", "")
	if !slices.Equal(done, []string{"2"}) || !errors.Is(err, errDisk) || !strings.Contains(err.Error(), "serial 1 is NOT cancelled") {
		t.Errorf("rename fails: %q, %v", done, err)
	}
	if err := CheckClient(dir, first); err != nil {
		t.Errorf("first: %v", err)
	}
	if err := CheckClient(dir, second); !errors.Is(err, ErrCancelled) {
		t.Errorf("second: %v", err)
	}

	rename = realRename
	swap(t, &syncDir, func(string) error { return errDisk })
	for range 2 { // again for what an earlier run left unsynced
		done, err = cancelClient(dir, "alice", "")
		if len(done) != 0 || !errors.Is(err, errDisk) || strings.Count(err.Error(), "is cancelled, but a power cut may undo it") != 2 {
			t.Errorf("sync fails: %q, %v", done, err)
		}
		if err := CheckClient(dir, first); !errors.Is(err, ErrCancelled) {
			t.Errorf("sync fails: %v", err)
		}
	}
	syncDir = realSync
	if done, err := cancelClient(dir, "alice", ""); err != nil || len(done) != 2 {
		t.Errorf("run again: %q, %v", done, err)
	}
}

// damagedPEM returns damaged forms of a good PEM file, by what is wrong.
func damagedPEM(good []byte) map[string][]byte {
	malformed := "-----BEGIN CERTIFICATE-----\n!\n-----END CERTIFICATE-----\n"
	return map[string][]byte{
		"empty":                      nil,
		"no PEM":                     []byte("x"),
		"cut short":                  good[:len(good)/2],
		"text after":                 append(slices.Clone(good), 'x'),
		"text before":                append([]byte("damaged\n"), good...),
		"written twice":              append(slices.Clone(good), good...),
		"malformed block before":     append([]byte(malformed), good...),
		"malformed block after":      append(slices.Clone(good), malformed...),
		"a block of another type":    append([]byte("-----BEGIN X-----\n-----END X-----\n"), good...),
		"headers in the first block": bytes.Replace(good, []byte("-----\n"), []byte("-----\na: b\n\n"), 1),
	}
}

// spec: certificate-authority / Client certificate check
func TestCheckClientCannotTell(t *testing.T) {
	dir := newDir(t)
	good := record(t, dir, "alice", 1, testNow)
	file := filepath.Join(dir, "users", "alice", "alice", "1", "cert.pem")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	issuing, err := loadIssuer(filepath.Join(dir, "issuing.pem"))
	if err != nil {
		t.Fatal(err)
	}
	named := func(name string) *x509.Certificate {
		template := &x509.Certificate{Subject: pkix.Name{CommonName: name}, SerialNumber: big.NewInt(1)}
		cert, err := issuing.issue(template, issuing.signer.Public(), 30, testNow)
		if err != nil {
			t.Fatal(err)
		}
		return cert
	}
	refuse := func(what, dir string, cert *x509.Certificate) {
		t.Helper()
		if err := CheckClient(dir, cert); err == nil || errors.Is(err, ErrCancelled) {
			t.Errorf("%s: %v, want an error that is not ErrCancelled", what, err)
		}
	}
	refuse("same name and serial, another certificate", dir, named("alice"))
	refuse("other capitals", dir, named("Alice"))
	refuse("never recorded", dir, named("bob"))
	refuse("no name", dir, named(""))
	refuse("a path", dir, named("../users/alice"))
	refuse("the server's own", dir, certsIn(t, filepath.Join(dir, "server.pem"))[0])
	refuse("no authority", filepath.Join(dir, "missing"), good)
	refuse("another authority", newDir(t), good)

	for what, damage := range damagedPEM(data) {
		write(t, file, damage)
		refuse(what, dir, good)
		if err := CheckClient(dir, good); err == nil || !strings.Contains(err.Error(), file) {
			t.Errorf("%s: %v does not name %s", what, err, file)
		}
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	refuse("no record", dir, good)
	if err := os.Mkdir(file, 0o700); err != nil {
		t.Fatal(err)
	}
	refuse("unreadable record", dir, good)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}

	write(t, file, data)
	if err := CheckClient(dir, good); err != nil {
		t.Errorf("restored: %v", err)
	}
}

// spec: certificate-authority / Client certificate check
func TestCancellationWins(t *testing.T) {
	dir := newDir(t)
	good := record(t, dir, "alice", 1, testNow)
	file := filepath.Join(dir, "users", "alice", "alice", "1", "cert.pem")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	cancelled := filepath.Join(filepath.Dir(file), "cancelled.pem")
	write(t, cancelled, data)
	if err := CheckClient(dir, good); !errors.Is(err, ErrCancelled) {
		t.Errorf("both files: %v", err)
	}
	for what, damage := range damagedPEM(data) {
		write(t, cancelled, damage)
		if err := CheckClient(dir, good); !errors.Is(err, ErrCancelled) {
			t.Errorf("cancelled, %s: %v", what, err)
		}
	}
}

// spec: certificate-authority / User names
func TestUserNames(t *testing.T) {
	for _, name := range []string{"a", "7", "Alpha-1_b.c", strings.Repeat("a", 64)} {
		if err := checkName(name); err != nil {
			t.Error(err)
		}
	}
	for _, name := range []string{"", ".", "..", ".a", "-a", "_a", "../alice", "a/b", `a\b`, "a b", "a\n", "é", "a:b", strings.Repeat("a", 65)} {
		if err := checkName(name); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%q", name)) {
			t.Errorf("%q: %v", name, err)
		}
	}
}

// spec: certificate-authority / Replaceable signing key
func TestClientFromOpaqueSigner(t *testing.T) {
	_, issuing := newAuthority(t, testNow)
	var signer crypto.Signer = opaqueSigner{issuing.signer}
	if _, err := (issuer{issuing.cert, signer}).newClient("alice", testNow); err != nil {
		t.Error(err)
	}
}
