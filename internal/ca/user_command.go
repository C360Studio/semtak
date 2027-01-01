package ca

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"
)

const userUsage = `usage: semtak user <command> [flags]

  add <name>      issue a certificate to a new user
  renew <name>    issue another certificate to an existing user
  cancel <name>   cancel a user's certificates
  list            show every certificate issued

'semtak user <command> -h' explains a command and lists its flags.
`

var issued = fmt.Sprintf(`
The certificate lasts at most %d days (two years) and never longer than the
authority. Its files go in a new folder under 'users' in the authority's
directory, which only you can read; copy them to the client yourself. They hold
the client's private key. The TAK files use the password %s, which everyone
knows, so it protects nothing: treat them as you would an unlocked key.
`, leafDays, p12Password)

var aboutUser = map[string]string{
	"add": `Issues a client certificate to a new user. The name is the identity the server
sees, not the callsign on the map: 1 to 64 letters, digits, dots, hyphens and
underscores, starting with a letter or digit. A name already in use is refused,
also with other capitals.
` + issued,
	"renew": `Issues another certificate to an existing user: before the old one ends, for
another device, or after a cancel. The old ones are not cancelled. Type the name
exactly as it was added.
` + issued,
	"cancel": `Cancels every certificate of a user, or only the one given with -serial. This
cannot be undone, but 'semtak user renew' gives the user a new certificate. Type
the name exactly as it was added. If the command fails, run it again: it goes on
with what is left.

Restoring an old backup of the authority's directory brings back what was
cancelled since. Cancel again after a restore.
`,
	"list": `Shows each certificate with its user, serial number and end date, by descending
start date for each user. The order of two issued in the same second does not
say which came last.
`,
}

// UserMain runs 'semtak user' with args and returns the exit code: 1 for a
// failure, 2 for a command line it cannot use.
func UserMain(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, userUsage)
		return 2
	}
	command := args[0]
	if command == "-h" || command == "-help" || command == "--help" || command == "help" {
		fmt.Fprint(stdout, userUsage)
		return 0
	}
	if aboutUser[command] == "" {
		fmt.Fprintf(stderr, "semtak user: unknown command %q\n%s", command, userUsage)
		return 2
	}

	operand := " <name>"
	if command == "list" {
		operand = ""
	}
	flags := flag.NewFlagSet("semtak user "+command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "usage: semtak user %s%s [flags]\n\n%s\n", command, operand, aboutUser[command])
		flags.PrintDefaults()
	}
	dir := flags.String("dir", filepath.Join(".semtak", "ca"), "the authority's directory")
	var asPEM bool
	var serial string
	switch command {
	case "add", "renew":
		flags.BoolVar(&asPEM, "pem", false, "write PEM files, for clients such as bbops, instead of the TAK files")
	case "cancel":
		flags.Func("serial", "cancel only the certificate with this serial, as 'semtak user list' prints it", func(s string) error {
			if s == "" { // such as an unset variable, which must not cancel everything
				return errors.New("the serial is empty")
			}
			serial = s
			return nil
		})
	}
	names, err := parseMixed(flags, args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	if command == "list" {
		if len(names) > 0 {
			fmt.Fprintf(stderr, "semtak user list: unexpected argument %q\n", names[0])
			return 2
		}
		err = runList(stdout, *dir, time.Now())
	} else {
		if len(names) != 1 {
			fmt.Fprintf(stderr, "semtak user %s: give one user name, not %d\n", command, len(names))
			return 2
		}
		if err := checkName(names[0]); err != nil {
			fmt.Fprintf(stderr, "semtak user %s: %v\n", command, err)
			return 2
		}
		if command == "cancel" {
			err = runCancel(stdout, *dir, names[0], serial)
		} else {
			err = runIssue(stdout, *dir, names[0], command == "renew", asPEM)
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "semtak user %s: %v\n", command, err)
		return 1
	}
	return 0
}

// parseMixed parses flags that come before or after the other arguments, which
// it returns. Package flag alone stops at the first argument.
func parseMixed(flags *flag.FlagSet, args []string) (others []string, err error) {
	for {
		if err := flags.Parse(args); err != nil {
			return nil, err
		}
		if flags.NArg() == 0 {
			return others, nil
		}
		others, args = append(others, flags.Arg(0)), flags.Args()[1:]
	}
}

func runIssue(w io.Writer, dir, name string, renew, asPEM bool) error {
	path, cert, err := issueClient(dir, name, renew, asPEM, time.Now())
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "Issued a certificate to %s: ends %s, serial %x\n", name, date(cert.NotAfter), cert.SerialNumber)
	fmt.Fprintf(w, "Its files are in %s\n\n", path)
	if asPEM {
		fmt.Fprintf(w, "  %s  the certificate\n  key.pem   its private key, NOT encrypted: keep it safe\n  ca.pem    the authority, to check the server with\n", recordFile)
	} else {
		fmt.Fprintf(w, "  %s  the certificate and its private key\n  %-*s  the authority, to check the server with\n\n", identityFile(name), len(identityFile(name)), trustStore)
		fmt.Fprintf(w, "The password of both is %s. Everyone knows it, so it does not protect the\nprivate key in %s: treat that file as you would an unlocked key.\n", p12Password, identityFile(name))
	}
	fmt.Fprintf(w, "\nBefore the certificate ends, or the client stops connecting, run:\n  %s\n", commandLine(dir, "user renew "+name))
	return nil
}

func runCancel(w io.Writer, dir, name, serial string) error {
	done, err := cancelClient(dir, name, serial)
	for _, s := range done {
		fmt.Fprintf(w, "Cancelled %s, serial %s\n", name, s)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "To give the user a new certificate, run:\n  %s\n", commandLine(dir, "user renew "+name))
	return nil
}

func runList(w io.Writer, dir string, now time.Time) error {
	records, err := listClients(dir)
	if len(records) == 0 {
		if err == nil {
			fmt.Fprintf(w, "No client certificate has been issued. To issue one, run:\n  %s\n", commandLine(dir, "user add <name>"))
		}
		return err
	}
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "USER\tENDS\tSTATUS\tSERIAL")
	for _, r := range records {
		var status []string
		if r.cancelled {
			status = append(status, "cancelled")
		}
		if now.After(r.cert.NotAfter) {
			status = append(status, "ended")
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%x\n", r.cert.Subject.CommonName, date(r.cert.NotAfter), strings.Join(status, ", "), r.cert.SerialNumber)
	}
	return errors.Join(err, table.Flush())
}
