// Command bssh is SSH to a network rather than a machine. See docs/design.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/genaforvena/bssh/internal/join"
	"github.com/genaforvena/bssh/internal/netfile"
	"github.com/genaforvena/bssh/internal/session"
)

const usage = `usage:
  bssh NETWORK                         open a shell on the network
  bssh NETWORK SCRIPT [ARG...]         run the shell program SCRIPT on the network
  bssh join NETWORK [--sudo]            set every machine of NETWORK up (needs admin rights once per machine)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "join":
		err = runJoin(os.Args[2:])
	case "-h", "--help", "help":
		fmt.Print(usage)
		return
	default:
		err = runSession(os.Args[1], os.Args[2:])
	}
	if err != nil {
		var status session.ExitStatus
		if errors.As(err, &status) {
			os.Exit(status.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "bssh:", err)
		os.Exit(1)
	}
}

func runJoin(args []string) error {
	fs := flag.NewFlagSet("join", flag.ContinueOnError)
	useSudo := fs.Bool("sudo", false, "ask for admin rights with sudo (default when not root)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("join: want exactly one network file, got %d arguments", fs.NArg())
	}
	n, err := netfile.Load(fs.Arg(0))
	if err != nil {
		return err
	}
	opts := join.Options{UseSudo: *useSudo, Log: os.Stderr}
	if !*useSudo && os.Geteuid() != 0 {
		opts.UseSudo = true
	}
	if err := join.Join(context.Background(), n, opts); err != nil {
		return err
	}
	names := make([]string, len(n.Machines))
	for i, m := range n.Machines {
		names[i] = m.Name
	}
	fmt.Printf("joined %s: %s\n", n.Name, strings.Join(names, " "))
	return nil
}

func runSession(netPath string, args []string) error {
	n, err := netfile.Load(netPath)
	if err != nil {
		return err
	}
	opts := session.Options{Log: os.Stderr}
	if len(args) > 0 {
		opts.Script = args[0]
		opts.Args = args[1:]
	}
	return session.Run(context.Background(), n, opts)
}
