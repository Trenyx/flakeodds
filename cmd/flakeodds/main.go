// Command flakeodds repeats Go tests or compares saved recordings.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	odds "github.com/Trenyx/flakeodds/internal/flakeodds"
)

func main() { os.Exit(cli(os.Args[1:])) }

type options struct {
	machine, markdown, quiet bool
	n                        int
	save                     string
	rate                     float64
}

func (o *options) flags(run bool) *flag.FlagSet {
	f := flag.NewFlagSet("flakeodds", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.BoolVar(&o.machine, "json", false, "write one JSON object")
	f.BoolVar(&o.markdown, "markdown", false, "format the report for Markdown")
	f.Func("catch", "require 95% detection per test at failure `rate` (e.g. 10%)", func(gate string) error {
		v, err := strconv.ParseFloat(strings.TrimSuffix(gate, "%"), 64)
		o.rate = v / 100
		if err != nil || !strings.HasSuffix(gate, "%") || !(o.rate > 0 && o.rate <= 1) {
			return errors.New("use a percentage above 0 and up to 100%")
		}
		return nil
	})
	if run {
		f.BoolVar(&o.quiet, "quiet", false, "suppress progress on stderr (run only)")
		f.IntVar(&o.n, "n", 10, "number of sequential runs (run only)")
		f.StringVar(&o.save, "save", "", "save each recording in `DIR` (run only)")
	}
	return f
}

func help(w io.Writer) {
	fmt.Fprintln(w, `flakeodds reports Go test failures and what repeated passes tell you.

  flakeodds run [options] [go test arguments]
    Repeat go test -json -count=1. Put options before Go arguments.
  flakeodds read [options] FILE...
    Compare one go test -json recording per file. Use - for stdin.

Options (choose at most one of -json and -markdown)
  -h, -help, --help
        show this help`)
	f := new(options).flags(true)
	f.SetOutput(w)
	f.PrintDefaults()
	fmt.Fprintln(w, `
Exit codes
  0  No failure seen and enough evidence for any requested gate.
  1  A test, package or build failed.
  2  Invalid arguments, unreadable input, command error or interruption.
  3  No failure seen, but evidence was incomplete or the gate was missed.`)
}

func cli(args []string) int {
	if len(args) == 0 {
		help(os.Stderr)
		return 2
	}
	var rep odds.Report
	var o options
	err := o.collect(args, &rep)
	if err == flag.ErrHelp {
		help(os.Stdout)
		return 0
	}
	if err != nil {
		rep.ExitCode = 2
		rep.Reason = clean(err.Error())
		fmt.Fprintln(os.Stderr, "Exit 2:", safe(rep.Reason))
		if errors.Is(err, badUsage) {
			fmt.Fprintln(os.Stderr, "Run flakeodds -h for help.")
			return 2
		}
	}
	if o.machine {
		data, err := json.Marshal(export(&rep))
		if err != nil {
			return 2
		}
		// Escape the bracket inside JSON strings without changing decoded data.
		data = bytes.ReplaceAll(data, []byte("##["), []byte(`##\u005b`))
		if _, err = os.Stdout.Write(append(data, '\n')); err != nil {
			return 2
		}
	} else if err == nil {
		render(&rep, o.markdown)
	}
	return rep.ExitCode
}

func isHelp(s string) bool {
	return s == "-h" || s == "-help" || s == "--help"
}

var badUsage = errors.New("invalid arguments")

func (o *options) collect(args []string, rep *odds.Report) error {
	if len(args) == 1 && (args[0] == "help" || isHelp(args[0])) {
		return flag.ErrHelp
	}
	run := args[0] == "run"
	if !run && args[0] != "read" {
		return fmt.Errorf("%w: expected run or read", badUsage)
	}
	f := o.flags(run)
	args = args[1:]
	end := 0
	for end < len(args) {
		a := args[end]
		if isHelp(a) {
			return flag.ErrHelp
		}
		if a == "--" {
			end++
			break
		}
		if !strings.HasPrefix(a, "-") {
			break
		}
		key, _, set := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(a, "-"), "-"), "=")
		if f.Lookup(key) == nil {
			break
		}
		end++
		if !set && key != "json" && key != "markdown" && key != "quiet" && end < len(args) {
			end++
		}
	}
	if err := f.Parse(args[:end]); err != nil {
		return fmt.Errorf("%w: %v", badUsage, err)
	}
	args = args[end:]
	n, save := o.n, o.save
	if run && n < 1 || o.machine && o.markdown {
		return fmt.Errorf("%w: use positive -n and at most one output format", badUsage)
	}
	if run {
		for _, a := range args {
			if a == "-args" || a == "--args" {
				break
			}
			if !strings.HasPrefix(a, "-") {
				continue
			}
			key, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "=")
			if key == "C" {
				return fmt.Errorf("%w: -C is unsupported, change directory first", badUsage)
			}
			if key == "count" || key == "test.count" || key == "json" {
				return fmt.Errorf("%w: go test -count and -json are controlled by run", badUsage)
			}
			if f.Lookup(key) != nil {
				return fmt.Errorf("%w: put -%s before Go arguments, e.g. flakeodds run -n 5 -race ./x", badUsage, key)
			}
		}
		if save != "" {
			if err := os.MkdirAll(save, 0700); err != nil {
				return err
			}
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		for i := 0; i < n; i++ {
			if !o.quiet {
				fmt.Fprintf(os.Stderr, "run %d of %d\n", i+1, n)
			}
			err := invoke(ctx, rep, args, save)
			if ctx.Err() != nil {
				return fmt.Errorf("series interrupted after %d of %d runs completed", i, n)
			}
			if err != nil {
				return err
			}
			if i == 0 && n > 1 && allBuildFailures(rep) {
				rep.Stopped = true
				break
			}
		}
	} else if err := readFiles(rep, args); err != nil {
		return err
	}
	rep.Finish(o.rate)
	return nil
}

func readFiles(rep *odds.Report, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: read needs files or - for stdin", badUsage)
	}
	seen := map[string]string{}
	stdin := os.Stdin
	for _, path := range args {
		if strings.HasPrefix(path, "-") && path != "-" {
			return fmt.Errorf("%w: unknown option %s", badUsage, path)
		}
		file := stdin
		if path != "-" {
			var err error
			file, err = os.Open(path)
			if err != nil {
				return err
			}
		} else if stdin == nil {
			return errors.New("duplicate recording -")
		} else {
			stdin = nil
		}
		h := sha256.New()
		err := readRecording(rep, io.TeeReader(file, h))
		if path != "-" {
			file.Close()
		}
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		sum := string(h.Sum(nil))
		if first, ok := seen[sum]; ok {
			return fmt.Errorf("duplicate recording %s (first seen in %s)", path, first)
		}
		seen[sum] = path
	}
	return nil
}

type diagnostic struct{ strings.Builder }

func (d *diagnostic) Write(b []byte) (int, error) {
	n := len(b)
	if left := 4096 - d.Len(); n > left {
		b = b[:left]
	}
	d.Builder.Write(b)
	return n, nil
}

func invoke(ctx context.Context, rep *odds.Report, args []string, save string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cmd := exec.Command("go", append([]string{"test", "-json", "-count=1"}, args...)...)
	var diag diagnostic
	cmd.Stderr = &diag
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer pipe.Close()
	var input io.Reader = pipe
	var file *os.File
	if save != "" {
		path := filepath.Join(save, fmt.Sprintf("%06d.jsonl", rep.Runs+1))
		file, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		input = io.TeeReader(pipe, file)
	}
	err = execute(ctx, cmd, func() error { return rep.Add(input) })
	if file != nil {
		if closeErr := file.Close(); closeErr != nil {
			return closeErr
		}
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return fmt.Errorf("go test: %w. %s", err, diag.String())
	}
	usable := false
	for _, p := range rep.Packages {
		if r := p.Runs[rep.Runs-1]; r != nil && (err == nil || r.Failed()) {
			usable = true
			break
		}
	}
	if !usable {
		return fmt.Errorf("go test produced no usable result; check package patterns and flags. %s", diag.String())
	}
	if diag.Len() > 0 {
		fmt.Fprintln(os.Stderr, safe(clean(diag.String())))
	}
	return nil
}

func allBuildFailures(rep *odds.Report) bool {
	for _, p := range rep.Packages {
		if p.Runs[0].Result != "build failed" {
			return false
		}
	}
	return true
}

func readRecording(rep *odds.Report, input io.Reader) error {
	if err := rep.Add(input); err != nil {
		return err
	}
	for _, p := range rep.Packages {
		if p.Runs[rep.Runs-1] != nil {
			return nil
		}
	}
	if n := len(rep.Incomplete); n > 0 && rep.Incomplete[n-1] == rep.Runs {
		return nil
	}
	if rep.IgnoredLines[rep.Runs-1] == 0 {
		return errors.New("empty recording (no test events). Use go test -json")
	}
	return errors.New("no Go test events found. Record with go test -json")
}
