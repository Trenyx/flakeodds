package main

import (
	"fmt"
	"math"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	odds "github.com/Trenyx/flakeodds/internal/flakeodds"
)

// GitHub Actions also recognizes commands after leading spaces.
func safe(s string) string {
	s = strings.ReplaceAll(s, "##[", "# #[")
	cmd := strings.TrimLeftFunc(s, unicode.IsSpace)
	if strings.HasPrefix(cmd, "::") {
		return s[:len(s)-len(cmd)] + "| " + cmd
	}
	return s
}

var major = regexp.MustCompile(`^v[0-9]+$`)

func shortName(pkg string) string {
	base := path.Base(pkg)
	if major.MatchString(base) && strings.Contains(pkg, "/") {
		return path.Base(path.Dir(pkg)) + "/" + base
	}
	return base
}

func needed(rate float64) string {
	n := sort.Search(math.MaxInt, func(n int) bool { return odds.Catch(n, rate) >= .95 })
	if n == math.MaxInt {
		return "more than " + count(n-1, "run")
	}
	return count(n, "run")
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, s)
}

func names[T any](m map[string]T) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func count(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}

func percent(p float64) string {
	if p >= .995 {
		return ">99%"
	}
	if p > 0 && p < .005 {
		return "<1%"
	}
	if p < .95 && 100*p > 94.5 {
		return fmt.Sprintf("%.1f%%", math.Min(100*p, 94.9))
	}
	return fmt.Sprintf("%.0f%%", 100*p)
}

const limit = 10

func list(items []string) string {
	if len(items) > limit {
		return fmt.Sprintf("%s, %d more omitted", strings.Join(items[:limit], ", "), len(items)-limit)
	}
	return strings.Join(items, ", ")
}

func runs(nums []int) string {
	if len(nums) == 1 {
		return "run " + strconv.Itoa(nums[0])
	}
	var items []string
	for _, v := range nums {
		items = append(items, strconv.Itoa(v))
	}
	return "runs " + list(items)
}

func cause(r *odds.Run) string {
	switch r.Result {
	case "timeout":
		if r.Trace {
			return "package timed out"
		}
		return "timeout text in package output"
	case "crash":
		if !r.Trace {
			if r.PanicTest != "" {
				return "panic text in " + r.PanicTest + " output"
			}
			return "crash text in package output"
		}
		if r.PanicTest == "" {
			return "package crashed"
		}
		if r.PanicFailed {
			return r.PanicTest + " panicked"
		}
		return "package crashed while " + r.PanicTest + " was running"
	case "build failed":
		return r.Result
	case "fail":
		return "package failed"
	default:
		return "recording ended without a result"
	}
}

type row struct{ label, detail, output string }
type groups map[string][]row

func (g groups) add(group, label, detail, output string) {
	g[group] = append(g[group], row{label, detail, output})
}

// Combine identical package diagnostics and count missing names by event.
func (g groups) problems(pkg string, p *odds.Package) map[string]int {
	type problem struct{ label, output string }
	var order []problem
	events := map[problem][]int{}
	grouped := map[string]int{}
	for i, r := range p.Runs {
		key := problem{label: "missing package"}
		if r != nil {
			if r.OK() {
				continue
			}
			hidden := 0
			for _, name := range r.Hidden {
				if p.Tests[name].CutOff == 0 {
					grouped[name]++
					hidden++
				}
			}
			if hidden > 0 {
				verb := "have"
				if hidden == 1 {
					verb = "has"
				}
				g.add("not in every run", "not in every run", fmt.Sprintf("%s  %s %s no result in run %d, after %s", pkg, count(hidden, "test"), verb, i+1, cause(r)), "")
			}
			if r.TestFailure && r.Result == "fail" {
				continue
			}
			key = problem{"package " + r.Result, r.Output}
			if !r.Trace && (r.Result == "crash" || r.Result == "timeout") {
				key.label = r.Result + " text"
			}
			if r.PanicFailed {
				key.output = ""
			}
		}
		if events[key] == nil {
			order = append(order, key)
		}
		events[key] = append(events[key], i+1)
	}
	for _, key := range order {
		detail := pkg + "  " + runs(events[key])
		if key.label == "missing package" {
			detail += " (" + count(len(p.Tests), "test") + ")"
		}
		g.add("package", key.label, detail, key.output)
	}
	return grouped
}

func evidence(s *odds.Summary, p *odds.Package) string {
	var parts []string
	if s.Fail > 0 {
		parts = append(parts, fmt.Sprintf("failed %d of %d (%s)", s.Fail, len(p.Runs), runs(s.FailingRuns)))
	}
	if s.CutOff == len(p.Runs) && p.CutOff == len(p.Runs) {
		parts = append(parts, "no result in any run")
	} else if s.CutOff > 0 {
		var cuts []string
		for _, n := range s.CutRuns {
			cuts = append(cuts, fmt.Sprintf("run %d: %s", n, cause(p.Runs[n-1])))
		}
		parts = append(parts, fmt.Sprintf("no result in %d of %d (%s)", s.CutOff, len(p.Runs), list(cuts)))
	}
	if s.Missing > 0 {
		parts = append(parts, "missing in "+count(s.Missing, "run"))
	}
	if s.Skip > 0 {
		parts = append(parts, "skipped in "+count(s.Skip, "run"))
	}
	return strings.Join(parts, ", ")
}

func render(rep *odds.Report, md bool) {
	indent := ""
	if md {
		indent = "    "
	}
	line := func(s string) { fmt.Println(indent + safe(clean(s))) }
	total, passed, min := 0, 0, rep.Runs
	bases := map[string]int{}
	for pkg, p := range rep.Packages {
		total += len(p.Tests)
		bases[shortName(pkg)]++
	}
	line(count(rep.Runs, "run") + ", " + count(total, "test"))
	fmt.Println()
	if rep.Stopped {
		line("Stopped after run 1 because no package built.")
	}
	g := groups{}
	var short []string
	eligible := false
	weakest := rep.Runs
	for _, pkg := range names(rep.Packages) {
		p := rep.Packages[pkg]
		if base := shortName(pkg); bases[base] == 1 {
			pkg = base
		}
		grouped := g.problems(pkg, p)
		for _, name := range names(p.Tests) {
			s := p.Tests[name]
			full := pkg + "." + name
			if s.Status != "always skipped" {
				eligible = true
			}
			if s.GateShort {
				short = append(short, full)
				if s.Trials < weakest {
					weakest = s.Trials
				}
			}
			if s.Status == "passed" {
				passed++
				if s.Trials < min {
					min = s.Trials
				}
				continue
			}
			if s.Fail > 0 && !s.IndependentFailure {
				continue
			}
			if s.Missing > 0 && grouped[name]+p.Missing == s.Missing && s.Fail+s.CutOff == 0 && (s.Skip == 0 || s.Pass == 0) {
				continue
			}
			g.add(s.Status, s.Status, full+"  "+evidence(s, p), s.Output)
		}
	}
	width := len("PASSED")
	for _, rows := range g {
		for _, r := range rows {
			if len(r.label) > width {
				width = len(r.label)
			}
		}
	}
	for _, group := range []string{"failed every time", "flaky", "package", "cut off", "not in every run", "always skipped"} {
		for i, r := range g[group] {
			if i == limit {
				line(fmt.Sprintf("  %d more %s rows omitted", len(g[group])-limit, group))
				break
			}
			line(fmt.Sprintf("%-*s %s", width, strings.ToUpper(r.label), r.detail))
			if r.output != "" {
				for _, s := range strings.Split(r.output, "\n") {
					line("    " + s)
				}
			}
		}
	}
	if passed > 0 {
		line(fmt.Sprintf("%-*s %s, %d of %s", width, "PASSED", count(passed, "test"), rep.Runs, count(rep.Runs, "run")))
		fmt.Println()
		if min < rep.Runs {
			line(fmt.Sprintf("Fewest uncached passes per test: %d.", min))
		}
		if min == 1 {
			line("What 1 pass is worth, per test:")
		} else {
			line(fmt.Sprintf("What %d passes are worth, per test:", min))
		}
		for _, d := range []int{10, 100} {
			line(fmt.Sprintf("  a test failing 1 time in %-3d would have shown up %s of the time", d, percent(odds.Catch(min, 1/float64(d)))))
		}
		if rep.GateRate == 0 && min < 29 {
			line("For 95% at 1 in 10, use 29 runs.")
		}
		line("This assumes independent runs and a constant failure rate.")
	}
	if rep.GateRate > 0 {
		gate := fmt.Sprintf("95%% gate at %.15g%% ", rep.GateRate*100)
		switch {
		case !eligible:
			line(gate + "not met. Each test needs " + needed(rep.GateRate) + " (no eligible tests)")
		case len(short) > 0:
			line(fmt.Sprintf("%snot met. Each test needs %s. The weakest had %d. Too few trials for %s", gate, needed(rep.GateRate), weakest, list(short)))
		case rep.ExitCode != 0:
			line(gate + "— each test had enough runs, but the report has failures or gaps.")
		default:
			line(gate + "met.")
		}
	}
	if rep.OrderWarning {
		line("Shuffle seeds are missing or repeated, so failures that depend on test order may not show up.")
	}
	ignored := 0
	for _, n := range rep.IgnoredLines {
		ignored += n
	}
	if ignored > 0 {
		line("Warning: ignored " + count(ignored, "line") + ".")
	}
	for _, w := range rep.Warnings {
		line("Warning: " + w + ".")
	}
	reason := rep.Reason
	if rep.ExitCode == 0 || rep.ExitCode == 3 {
		reason = "no failure seen in " + count(rep.Runs, "run")
		if rep.ExitCode == 3 {
			reason += ", but insufficient evidence"
		}
	}
	line(fmt.Sprintf("Exit %d: %s.", rep.ExitCode, reason))
}
