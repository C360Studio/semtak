package ca

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"path/filepath"
	"time"
)

var aboutPackage = fmt.Sprintf(`Writes <user>-<client>.zip in the working directory: one file that gives an app
the authority to trust, the user's certificate and the connection settings. Copy
it to the device and import it there as a data package.

  atak     UNTESTED on a real device. Follows what ATAK 5.5.1's own import code
           is recorded as accepting.
  itak     UNTESTED. Put together from other servers and guides, which disagree.
  wintak   UNTESTED. Put together from two other servers; nobody confirms it.

The file holds the user's private key. Its password, %s, is known to
everyone, so treat the file as you would an unlocked key and delete your copies
once the device is connected.

It uses the user's newest certificate that is not cancelled, is in date and was
not made with -pem. For a second device, run 'semtak user renew' first, then
compare the serial number printed here with the one renew printed. If they
differ, do not hand the file over: it holds another device's certificate.

Give -host an address you gave to 'semtak ca init' or 'semtak ca server'. ATAK
does not compare the two; whether iTAK and WinTAK do is not known.
`, p12Password)

// PackageMain runs 'semtak package' with args and returns the exit code: 1 for a
// failure, 2 for a command line it cannot use.
func PackageMain(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("semtak package", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "usage: semtak package <user> -client atak|itak|wintak -host <address> [flags]\n\n%s\n", aboutPackage)
		flags.PrintDefaults()
	}
	dir := flags.String("dir", filepath.Join(".semtak", "ca"), "the authority's directory")
	client := flags.String("client", "", "the app the file is for: atak, itak or wintak (required)")
	port := flags.Int("port", 8089, "the server's port for TAK clients")
	var host string
	flags.Func("host", "the server's name or IPv4 address, as the device reaches it (required)", func(s string) error {
		if host != "" { // 'semtak ca init' takes several
			return errors.New("give one address; a package holds one connection")
		}
		// Not net.ParseIP, which takes ::ffff:192.0.2.1 for an IPv4 address.
		if ip, err := netip.ParseAddr(s); err == nil && ip.Is6() {
			return errors.New("the apps' settings cannot hold an IPv6 address; give an IPv4 address or a name")
		}
		host = s
		return checkHost(s)
	})
	names, err := parseMixed(flags, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}

	build := map[string]func(credentials, string, int, time.Time) ([]byte, error){
		"atak": atakPackage, "itak": itakPackage, "wintak": wintakPackage,
	}[*client]
	switch {
	case len(names) != 1:
		err = fmt.Errorf("give one user name, not %d", len(names))
	case build == nil:
		err = fmt.Errorf("-client is %q; give atak, itak or wintak", *client)
	case host == "":
		err = errors.New("-host is required")
	case *port < 1 || *port > 65535:
		err = fmt.Errorf("-port is %d; give 1 to 65535", *port)
	default:
		err = checkName(names[0])
	}
	if err != nil {
		fmt.Fprintf(stderr, "semtak package: %v\n", err)
		return 2
	}

	now := time.Now()
	c, unread, err := preparePackage(*dir, names[0], now)
	if unread != nil {
		fmt.Fprintf(stderr, "semtak package: skipped what cannot be read: %v\n", unread)
	}
	var data []byte
	if err == nil {
		data, err = build(c, host, *port, now)
	}
	file := c.user + "-" + *client + ".zip"
	if err == nil {
		err = writePackage(file, data)
	}
	if err != nil {
		fmt.Fprintf(stderr, "semtak package: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Wrote %s, for %s to connect to %s:%d\n", file, c.user, host, *port)
	fmt.Fprintf(stdout, "Its certificate ends %s, serial %x\n\n", date(c.cert.NotAfter), c.cert.SerialNumber)
	fmt.Fprintf(stdout, "WARNING: the file holds %s's private key, and its password does not protect it.\nWhoever has the file can connect as %s. If it is lost, run:\n  %s\n", c.user, c.user, commandLine(*dir, fmt.Sprintf("user cancel %s -serial %x", c.user, c.cert.SerialNumber)))
	return 0
}

// preparePackage refuses a working directory inside the authority, where the
// package would be taken for a user or a certificate.
func preparePackage(dir, name string, now time.Time) (c credentials, unread, err error) {
	if dir, err = resolveDir(dir); err != nil {
		return c, nil, err
	}
	wd, err := resolveDir(".")
	if err != nil {
		return c, nil, err
	}
	if err := checkOutside(dir, wd); err != nil {
		return c, nil, err
	}
	return loadCredentials(dir, name, now)
}
