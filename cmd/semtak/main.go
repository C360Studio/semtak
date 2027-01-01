// Command semtak is a TAK-compatible server built on SemEngine.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/c360studio/semtak/internal/ca"
	"github.com/c360studio/semtak/internal/host"
)

// version is set at build time with -ldflags "-X main.version=<tag>".
var version = "dev"

const usage = `usage: semtak <command> [flags]

  run        start the server and serve until SIGINT or SIGTERM
  validate   check a configuration without starting anything
  ca         create and manage the certificate authority
  user       issue, list and cancel client certificates
  package    write a file that brings ATAK, iTAK or WinTAK on
  version    print the version

'semtak <command> -h' lists a command's flags.`

func main() {
	os.Exit(run(os.Args[1:]))
}

// run executes one command and returns the exit code: 1 for a failure, 2 for a
// command line it cannot use.
func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	if args[0] == "ca" {
		return ca.Main(args[1:], os.Stdout, os.Stderr)
	}
	if args[0] == "user" {
		return ca.UserMain(args[1:], os.Stdout, os.Stderr)
	}
	if args[0] == "package" {
		return ca.PackageMain(args[1:], os.Stdout, os.Stderr)
	}
	flags := flag.NewFlagSet("semtak "+args[0], flag.ContinueOnError)
	var opts host.Options
	var command func() error
	switch args[0] {
	case "run":
		configFlag(flags, &opts)
		flags.StringVar(&opts.DataDir, "data-dir", ".semtak", "directory of the built-in NATS server's store; unused with -nats-url")
		flags.Func("nats-url", "use this NATS server instead of the built-in one", func(url string) error {
			if url == "" { // such as an unset variable in a service file
				return errors.New("the URL is empty")
			}
			opts.NATSURL = url
			return nil
		})
		command = func() error { return serve(opts) }
	case "validate":
		configFlag(flags, &opts)
		command = func() error { return host.Validate(opts.ConfigPath) }
	case "version":
		command = func() error { fmt.Println("semtak", version); return nil }
	default:
		fmt.Fprintf(os.Stderr, "semtak: unknown command %q\n%s\n", args[0], usage)
		return 2
	}
	if err := flags.Parse(args[1:]); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "semtak %s: unexpected argument %q\n", args[0], flags.Arg(0))
		return 2
	}
	if err := command(); err != nil {
		fmt.Fprintf(os.Stderr, "semtak %s: %v\n", args[0], err)
		return 1
	}
	return 0
}

func configFlag(flags *flag.FlagSet, opts *host.Options) {
	flags.StringVar(&opts.ConfigPath, "config", "", "SemEngine configuration file, JSON (default: built in)")
}

func serve(opts host.Options) error {
	ctx, restore := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer restore()
	// After the first signal the default handling is back, so a second one ends
	// a shutdown that hangs.
	context.AfterFunc(ctx, restore)
	opts.Logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	return host.Run(ctx, opts)
}
