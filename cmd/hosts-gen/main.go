// Command hosts-gen renders and validates Linux hosts files.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/rc3dmi/hosts-gen/internal/hostsfile"
	"github.com/rc3dmi/hosts-gen/internal/render"
)

// Set with -ldflags -X.
var (
	version = "dev"
	commit  = "dev"
	date    = "dev"
)

const usage = `Usage:
  hosts-gen render [--root DIR] [--template FILE] [--data FILE|-] [-o FILE]
  hosts-gen check FILE
  hosts-gen version
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	var err error
	switch args[0] {
	case "render":
		err = cmdRender(args[1:], stdin, stdout, stderr)
	case "check":
		err = cmdCheck(args[1:], stderr)
	case "version":
		_, _ = fmt.Fprintf(stdout, "hosts-gen %s (commit %s, built %s)\n", version, commit, date)
	case "-h", "--help", "help":
		_, _ = fmt.Fprint(stdout, usage)
	default:
		err = usageError{fmt.Sprintf("unknown command %q\n\n%s", args[0], usage)}
	}
	var ue usageError
	switch {
	case err == nil:
		return 0
	case errors.Is(err, flag.ErrHelp):
		return 0
	case errors.As(err, &ue):
		_, _ = fmt.Fprintln(stderr, "hosts-gen:", err)
		return 2
	default:
		_, _ = fmt.Fprintln(stderr, "hosts-gen:", err)
		return 1
	}
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func parseFlags(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return usageError{err.Error()}
	}
	return nil
}

func cmdRender(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := newFlagSet("render", stderr)
	root := fs.String("root", ".", "template root directory")
	tmpl := fs.String("template", "base.hosts.tmpl", "template file, relative to root")
	dataArg := fs.String("data", "", "JSON object file, or - for stdin")
	outArg := fs.String("o", "", "output file (default stdout)")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return usageError{fmt.Sprintf("render: unexpected argument %q", fs.Arg(0))}
	}
	data, err := readData(*dataArg, stdin)
	if err != nil {
		return err
	}
	res, err := render.Render(*root, *tmpl, data)
	if err != nil {
		return err
	}
	for _, w := range res.Warnings {
		_, _ = fmt.Fprintln(stderr, w)
	}
	if *outArg == "" {
		_, err = stdout.Write(res.Output)
		return err
	}
	return writeAtomic(*outArg, res.Output)
}

func readData(arg string, stdin io.Reader) (map[string]any, error) {
	if arg == "" {
		return map[string]any{}, nil
	}
	r := stdin
	name := "stdin"
	if arg != "-" {
		f, err := os.Open(arg)
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		r, name = f, arg
	}
	dec := json.NewDecoder(r)
	dec.UseNumber()
	var data map[string]any
	if err := dec.Decode(&data); err != nil {
		return nil, fmt.Errorf("%s: data must be a JSON object: %w", name, err)
	}
	if dec.More() {
		return nil, fmt.Errorf("%s: unexpected data after JSON object", name)
	}
	if data == nil {
		data = map[string]any{}
	}
	return data, nil
}

func writeAtomic(path string, content []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".hosts-gen-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func cmdCheck(args []string, stderr io.Writer) error {
	fs := newFlagSet("check", stderr)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return usageError{"check: exactly one FILE is required"}
	}
	name := fs.Arg(0)
	data, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	res, err := hostsfile.Validate(name, data)
	for _, w := range res.Warnings {
		_, _ = fmt.Fprintln(stderr, w)
	}
	if err != nil {
		return err
	}
	if !bytes.HasSuffix(data, []byte("\n")) || bytes.HasSuffix(data, []byte("\n\n")) {
		_, _ = fmt.Fprintf(stderr, "%s: warning: file does not end with exactly one newline\n", name)
	}
	return nil
}
