// Package flakeodds compares recordings of go test -json.
package flakeodds

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Report accumulates invocations in argument order. Start with its zero value.
type Report struct {
	Runs         int
	IgnoredLines []int
	Incomplete   []int
	Packages     map[string]*Package
	Warnings     []string
	ExitCode     int
	Reason       string
	GateRate     float64
	Stopped      bool
	OrderWarning bool
}

// Package groups names within one import path. Nil runs mean absence.
type Package struct {
	Summary
	Runs  []*Run
	Tests map[string]*Summary
}

// Run describes one package within a recording.
type Run struct {
	Result, FailedBuild             string
	Cached, RaceOutput, TestFailure bool
	Hidden                          []string
	Output                          string
	PanicTest                       string
	PanicFailed                     bool
	started, buildText              bool
	shuffleSeed                     string
	Trace                           bool // Go trace lines followed the diagnostic in the same output stream.
	tests                           map[string]*observation
	lastLog                         string
	logs, best                      excerpt
	source                          string
}

// Summary counts recordings. Different outcomes can overlap within a recording.
type Summary struct {
	Status                                    string
	Pass, Fail, Skip, Missing, CutOff, Trials int
	FailingRuns, CutRuns                      []int
	Output                                    string
	IndependentFailure, GateShort             bool
	repeats                                   int
}

type observation struct {
	pass, fail, skip, open, restarted bool
	ends                              int
	output                            excerpt
	failure                           string
}

type event struct {
	Action, Package, Test, Output, FailedBuild, ImportPath, OutputType string
}

func (r *Run) OK() bool { return r.Result == "pass" || r.Result == "skip" }

func (r *Run) Failed() bool { return !r.OK() && r.Result != "cut off" }

func (r *Run) add(e event) {
	if e.Action == "output" {
		if e.Test == "" && strings.HasPrefix(e.Output, "-test.shuffle ") {
			r.shuffleSeed = strings.TrimSpace(strings.TrimPrefix(e.Output, "-test.shuffle "))
		}
		r.log(e)
		return
	}
	if e.Test == "" {
		if e.FailedBuild != "" {
			r.FailedBuild = e.FailedBuild
		}
		switch e.Action {
		case "start":
			r.started = true
		case "pass", "fail", "skip":
			r.Result = e.Action
		}
		return
	}
	if strings.HasPrefix(e.Test, "Benchmark") {
		return
	}
	o := r.tests[e.Test]
	if o == nil {
		o = &observation{}
		r.tests[e.Test] = o
	}
	switch e.Action {
	case "run":
		o.restarted = o.restarted || o.open
		o.output = excerpt{}
		fallthrough
	case "pause", "cont":
		o.open = true
		return
	case "pass":
		o.pass = true
	case "skip":
		o.skip = true
	case "fail":
		if !o.fail {
			o.failure = o.output.String()
		}
		r.diagnostic(e.Test, o.output)
		o.fail = true
		r.TestFailure = true
	}
	o.output = excerpt{}
	o.ends++
	o.open = false
}

func (r *Run) finish() {
	for name, o := range r.tests {
		if o.open {
			r.diagnostic(name, o.output)
		}
	}
	if r.Result == "fail" {
		r.Cached = false
	}
	r.diagnostic("", r.logs)
	if r.best.priority == 2 {
		r.logs = r.best
		r.Trace = r.Result == "fail" && r.logs.trace
		if r.logs.panicText {
			r.PanicTest = r.source
		}
		r.best = excerpt{}
	}
	if o := r.tests[r.PanicTest]; o != nil {
		r.PanicFailed = o.fail && !o.open
	}
	switch {
	// A build-fail can precede a package start or stand alone for a dependency.
	case r.Result == "" && r.FailedBuild != "", r.Result == "fail" && (r.buildText || r.FailedBuild != ""):
		r.Result = "build failed"
	case r.Result == "":
		r.Result = "cut off"
	case r.Result == "fail" && r.logs.timeout:
		r.Result = "timeout"
	case r.Result == "fail" && r.logs.crash:
		r.Result = "crash"
	}
	if r.Result == "fail" && !r.TestFailure && r.logs.priority == 0 {
		if o := r.tests[r.lastLog]; o != nil && o.open {
			r.logs.add(o.output.String(), 0)
		}
	}
	if !r.OK() {
		r.Output = r.logs.String()
	}
	r.logs = excerpt{}
}

var buildLine = regexp.MustCompile(`^FAIL\t(\S+) \[(build|setup) failed\]$`)
var eventFragment = regexp.MustCompile(`(Time|Action|Package|Test|Elapsed|Output|OutputType|ImportPath|FailedBuild)"\s*:`)

// Add reads one invocation. Discard the report on error.
func (rep *Report) Add(input io.Reader) error {
	if rep.Packages == nil {
		rep.Packages = make(map[string]*Package)
	}
	index := rep.Runs
	rep.Runs++
	ignored := 0
	damaged := false
	diagnostics := map[string]*excerpt{}
	b := bufio.NewReaderSize(input, 64<<10)
	for {
		line, err := b.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return err
		}
		if len(line) == 0 {
			break
		}
		var e event
		line = bytes.TrimSpace(line)
		if len(line) > 0 && line[0] == '{' {
			if json.Unmarshal(line, &e) != nil || e.Action == "" {
				damaged = damaged || e.Action == ""
				ignored++
				continue
			}
		} else if match := buildLine.FindSubmatch(line); match != nil {
			e.Package = string(match[1])
			e.Action, e.FailedBuild = "fail", e.Package
		} else {
			damaged = damaged || bytes.HasPrefix(line, []byte("FAIL")) || eventFragment.Match(line)
			ignored++
			continue
		}
		switch e.Action {
		case "build-output":
			// Successful compilers can emit diagnostics for untested dependencies.
			if diagnostics[e.ImportPath] == nil {
				diagnostics[e.ImportPath] = new(excerpt)
			}
			diagnostics[e.ImportPath].add(e.Output, 1)
			continue
		case "build-fail":
			e.Package, _, _ = strings.Cut(e.ImportPath, " [")
			e.FailedBuild = e.ImportPath
		case "start", "pass", "fail", "skip", "output", "attr", "artifacts", "bench":
		case "run", "pause", "cont":
			if e.Test == "" {
				ignored++
				continue
			}
		default:
			continue
		}
		if e.Package == "" || (e.Action == "start" && e.Test != "") {
			ignored++
			continue
		}
		p := rep.Packages[e.Package]
		if p == nil {
			p = &Package{Runs: make([]*Run, index), Tests: map[string]*Summary{}}
			rep.Packages[e.Package] = p
		}
		if len(p.Runs) == index {
			p.Runs = append(p.Runs, &Run{tests: map[string]*observation{}})
		}
		r := p.Runs[index]
		// Package output may trail its verdict. Test events belong before it.
		if (r.started && e.Action == "start") || (r.Result != "" && (e.Test != "" || e.Action != "output")) {
			return fmt.Errorf("multiple runs for %s: save each run in its own file", e.Package)
		}
		if e.Action == "attr" || e.Action == "artifacts" || e.Action == "bench" {
			continue
		}
		if e.FailedBuild != "" && r.FailedBuild == "" {
			if d := diagnostics[e.FailedBuild]; d != nil {
				r.logs = *d
			}
		}
		r.add(e)
	}
	if damaged {
		rep.Incomplete = append(rep.Incomplete, rep.Runs)
		rep.warn("damaged recording line")
	}
	rep.IgnoredLines = append(rep.IgnoredLines, ignored)
	for _, p := range rep.Packages {
		if len(p.Runs) == index {
			p.Runs = append(p.Runs, nil)
		} else {
			p.Runs[index].finish()
		}
	}
	return nil
}
