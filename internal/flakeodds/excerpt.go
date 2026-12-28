package flakeodds

import (
	"regexp"
	"strings"
)

var goroutineHeader = regexp.MustCompile(`^goroutine [0-9]+ \[[^]]+\]:$`)

// Keep the tail of ordinary logs, but the beginning of explicit errors
// and the application locations in stack traces.
type excerpt struct {
	lines                                  []string
	priority                               int
	shortened                              bool
	crash, timeout, race, panicText, trace bool
}

func (x *excerpt) add(text string, priority int) {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if priority > x.priority {
			x.shortened = x.shortened || len(x.lines) > 0
			x.lines = nil
			x.priority = priority
		}
		if priority < x.priority {
			x.shortened = true
			continue
		}
		if len(x.lines) == 4 {
			x.shortened = true
			if priority > 0 {
				return
			}
			x.lines = x.lines[1:]
		}
		if len(line) > 200 {
			line = strings.ToValidUTF8(line[:200], "") + "…"
			x.shortened = true
		}
		x.lines = append(x.lines, line)
	}
}

func (x *excerpt) String() string {
	s := strings.Join(x.lines, "\n")
	if x.shortened {
		s += "\n[shortened]"
	}
	return s
}

func (r *Run) log(e event) {
	s := e.Output
	line := strings.TrimSpace(s)
	if e.Test == "" {
		prefix := "ok  \t" + e.Package + "\t"
		if strings.HasPrefix(s, prefix) {
			field, _, _ := strings.Cut(strings.TrimRight(s[len(prefix):], "\r\n"), "\t")
			r.Cached = field == "(cached)"
		}
		if match := buildLine.FindStringSubmatch(line); match != nil && match[1] == e.Package {
			r.buildText = true
		}
	}
	test := e.Test != "" && !strings.HasPrefix(e.Test, "Benchmark")
	// Older, non-verbose test2json streams can start with a failure frame.
	if test && r.tests[e.Test] == nil && strings.HasPrefix(line, "--- FAIL: "+e.Test+" (") {
		r.tests[e.Test] = &observation{open: true}
	}
	if e.OutputType == "frame" || strings.HasPrefix(s, "=== ") || strings.HasPrefix(line, "--- ") || strings.HasPrefix(s, "FAIL\t") {
		return
	}
	x := &r.logs
	if test {
		o := r.tests[e.Test]
		if o == nil || !o.open {
			return
		}
		r.lastLog = e.Test
		x = &o.output
	}
	priority := 0
	switch {
	case strings.HasPrefix(s, "panic: test timed out after "), strings.HasPrefix(s, "*** Test killed: ran too long"):
		*x = excerpt{timeout: true, race: x.race, shortened: len(x.lines) > 0}
		priority = 2
	case strings.HasPrefix(s, "panic: "), strings.HasPrefix(s, "fatal error: "), strings.HasPrefix(s, "signal: "), strings.HasPrefix(s, "SIGSEGV:"):
		*x = excerpt{crash: true, race: x.race, shortened: len(x.lines) > 0}
		x.panicText = strings.HasPrefix(s, "panic: ")
		priority = 2
	case strings.Contains(s, "WARNING: DATA RACE"):
		x.race = true
		priority = 2
	case e.OutputType == "error", e.OutputType == "error-continue",
		strings.HasPrefix(s, "flag provided but not defined:"), strings.HasPrefix(s, "flag needs an argument:"),
		strings.HasPrefix(s, "invalid value ") && strings.Contains(s, "for flag"):
		priority = 1
	case x.crash || x.timeout || x.race:
		if x.timeout && (line == "running tests:" || strings.HasPrefix(line, "testing.(*M).startAlarm.func")) {
			x.trace = true
		}
		if (x.crash || x.timeout) && goroutineHeader.MatchString(line) {
			x.trace = true
		}
		path := strings.ReplaceAll(line, "\\", "/")
		if x.crash && strings.HasPrefix(line, "created by ") {
			// Keep the creator even when application frames filled the excerpt.
			if len(x.lines) == 4 {
				x.lines = x.lines[:3]
				x.shortened = true
			}
			priority = 2
		} else if applicationFrame(path) {
			priority = 2
		}
	}
	x.add(s, priority)
}

// Only failed or unfinished tests contribute diagnostic text to the package.
func (r *Run) diagnostic(name string, x excerpt) {
	r.RaceOutput = r.RaceOutput || x.race
	// Keep the excerpt and its attribution together. Break ties by test name.
	rank, best := x.rank(), r.best.rank()
	if rank > best || rank == best && name < r.source {
		r.best, r.source = x, name
	}
}

func (x excerpt) rank() int {
	switch {
	case x.trace:
		return 4
	case x.timeout:
		return 3
	case x.crash:
		return 2
	case x.race:
		return 1
	}
	return 0
}

func applicationFrame(path string) bool {
	if !strings.Contains(path, ".go:") {
		return false
	}
	for _, skip := range []string{"/runtime/", "/testing/", "/_testmain.go:", "/time/sleep.go:"} {
		if strings.Contains("/"+path, skip) {
			return false
		}
	}
	return true
}
