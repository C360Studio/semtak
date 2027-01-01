package ca

import (
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
)

const usage = `usage: semtak ca <command> [flags]

  init          create the authority and the server certificate
  export-root   move the root key to offline storage
  server        replace the server certificate: a new address, or a new two years

'semtak ca <command> -h' explains a command and lists its flags.
`

var profile = fmt.Sprintf(`All keys are RSA, %d bits, with SHA-256 signatures. The root and the issuing
authority last %d days (ten years). The server certificate lasts at most %d days
(two years) and never longer than the authority. Each certificate is dated 24
hours back, for devices whose clock is behind.
`, keyBits, authorityDays, leafDays)

var about = map[string]string{
	"init": `Creates a root authority, an issuing authority under it and a server certificate,
in a new directory only you can read. An existing directory is refused.

` + profile + `
Dates come from this machine's clock: check the ones printed. Move the root key
off this machine with 'semtak ca export-root'. To keep it off entirely, run init
on another computer and copy everything except root.pem.
`,
	"export-root": `Writes the root certificate and key to a new file outside the authority
directory, checks the copy, then deletes root.pem. Everything else keeps working.

The copy is NOT encrypted: lock it away. Deleting a file does not wipe a flash
card, and a power cut just after the command can bring root.pem back, so check
that it is gone. Nothing in semtak reads the exported file.
`,
	"server": `Replaces the server's key and certificate. Clients need nothing new; a running
server must be restarted. Give every address again: the old ones are not kept.
If it fails, the old certificate stays.

` + profile,
}

// Main runs 'semtak ca' with args and returns the exit code: 1 for a failure, 2
// for a command line it cannot use.
func Main(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	name := args[0]
	if name == "-h" || name == "-help" || name == "--help" || name == "help" {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if about[name] == "" {
		fmt.Fprintf(stderr, "semtak ca: unknown command %q\n%s", name, usage)
		return 2
	}

	flags := flag.NewFlagSet("semtak ca "+name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "usage: semtak ca %s [flags]\n\n%s\n", name, about[name])
		flags.PrintDefaults()
	}
	dir := flags.String("dir", filepath.Join(".semtak", "ca"), "the authority's directory")
	var out string
	var hosts []string
	if name == "export-root" {
		flags.StringVar(&out, "out", "", "the file to write, which must not exist (required)")
	} else {
		flags.Func("host", "an address or name clients such as bbops connect to; repeat for each.\nlocalhost, 127.0.0.1 and ::1 are always included", func(host string) error {
			hosts = append(hosts, host)
			return checkHost(host)
		})
	}
	if err := flags.Parse(args[1:]); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "semtak ca %s: unexpected argument %q\n", name, flags.Arg(0))
		return 2
	}
	if name == "export-root" && out == "" {
		fmt.Fprintln(stderr, "semtak ca export-root: -out is required")
		return 2
	}

	var err error
	switch name {
	case "init":
		err = runInit(stdout, *dir, hosts)
	case "export-root":
		if out, err = exportRoot(*dir, out); err == nil {
			fmt.Fprintf(stdout, "The root key is now in %s, unencrypted, and no longer in %s. Move it off this machine and lock it away.\n", out, *dir)
		}
	case "server":
		var cert *x509.Certificate
		if cert, err = replaceServer(*dir, hosts, time.Now()); err == nil {
			printServer(stdout, *dir, cert)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "semtak ca %s: %v\n", name, err)
		return 1
	}
	return 0
}

func runInit(stdout io.Writer, dir string, hosts []string) error {
	certs, err := create(dir, hosts, time.Now())
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Created an authority in %s. Check that these dates are right:\n\n", dir)
	for _, cert := range certs[:2] {
		fmt.Fprintf(stdout, "%-18s ends %s, serial %x\n", cert.Subject.CommonName, date(cert.NotAfter), cert.SerialNumber)
	}
	printServer(stdout, dir, certs[2])
	fmt.Fprintf(stdout, "\nThe root key is still on this machine. Move it off with:\n  %s\n", commandLine(dir, "ca export-root -out <file on removable storage>"))
	return nil
}

func printServer(w io.Writer, dir string, cert *x509.Certificate) {
	names := cert.DNSNames
	for _, ip := range cert.IPAddresses {
		names = append(names, ip.String())
	}
	fmt.Fprintf(w, "%-18s ends %s, for %s\n", cert.Subject.CommonName, date(cert.NotAfter), strings.Join(names, ", "))
	fmt.Fprintf(w, "Before the server certificate ends, or clients stop connecting, run this with every address:\n  %s\n", commandLine(dir, "ca server -host <address>"))
}
