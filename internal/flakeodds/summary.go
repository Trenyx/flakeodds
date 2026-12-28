package flakeodds

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

// Catch returns the detection probability for n independent runs at rate p.
func Catch(n int, p float64) float64 {
	if n == 0 {
		return 0
	}
	return -math.Expm1(float64(n) * math.Log1p(-p))
}

func (rep *Report) warn(w string) {
	for _, v := range rep.Warnings {
		if v == w {
			return
		}
	}
	rep.Warnings = append(rep.Warnings, w)
}

func (s *Summary) count(o *observation, cached bool, i int) {
	if o.pass {
		s.Pass++
	}
	if o.fail {
		s.Fail++
		s.FailingRuns = append(s.FailingRuns, i)
		if s.Fail == 1 {
			s.Output = o.failure
		}
	}
	if o.skip {
		s.Skip++
	}
	if o.open || o.restarted {
		s.CutOff++
		s.CutRuns = append(s.CutRuns, i)
	}
	if !cached && (o.pass || o.fail) {
		s.Trials++
	}
}

func (s *Summary) classify() {
	switch {
	case s.Pass > 0 && s.Fail > 0:
		s.Status = "flaky"
	case s.CutOff > 0:
		s.Status = "cut off"
	case s.Missing > 0 || s.Skip > 0 && s.Pass+s.Fail > 0:
		s.Status = "not in every run"
	case s.Pass+s.Fail == 0:
		s.Status = "always skipped"
	case s.Fail > 0:
		s.Status = "failed every time"
	default:
		s.Status = "passed"
	}
}

// Finish computes summaries once after Add. Pass a failure rate in (0,1]
// to require 95 percent detection, or zero to disable the gate.
func (rep *Report) Finish(rate float64) {
	rep.GateRate = rate
	failed, short, ran := false, len(rep.Incomplete) > 0, false
	for _, p := range rep.Packages {
		race := 0
		seeds := make(map[int64]bool)
		for i, r := range p.Runs {
			if r == nil {
				p.Missing++
				rep.warn("package sets differ")
				continue
			}
			if seed, err := strconv.ParseInt(r.shuffleSeed, 10, 64); err == nil {
				seeds[seed] = true
			}
			if r.Cached {
				rep.warn("(cached) in package output counts as zero trials")
			}
			if r.RaceOutput {
				race++
			}
			result := observation{
				pass:    r.Result == "pass",
				skip:    r.Result == "skip",
				open:    r.Result == "cut off",
				fail:    r.Failed(),
				failure: r.Output,
			}
			p.count(&result, r.Cached, i+1)
			parents := map[string]bool{}
			for name, o := range r.tests {
				if !o.fail {
					continue
				}
				for j := strings.LastIndexByte(name, '/'); j >= 0; j = strings.LastIndexByte(name, '/') {
					name = name[:j]
					parents[name] = true
				}
			}
			for name, o := range r.tests {
				s := p.Tests[name]
				if s == nil {
					s = &Summary{Missing: rep.Runs}
					p.Tests[name] = s
				}
				s.Missing--
				if o.fail && !parents[name] && !s.IndependentFailure {
					s.Output = o.failure
					s.IndependentFailure = true
				}
				if o.ends > 1 {
					rep.warn("repeated results in one recording count as one run")
				}
				if o.ends > 0 {
					if s.repeats > 0 && s.repeats != o.ends {
						rep.warn("repeat counts differ")
					}
					s.repeats = o.ends
				}
				// Go can attach a package pass to a test that called syscall.Exit(0).
				if result.open && o.pass {
					o.pass, o.open = false, true
				}
				s.count(o, r.Cached, i+1)
			}
		}
		if race > 0 {
			rep.warn("race report text seen")
			if race < rep.Runs-p.Missing {
				rep.warn("race report text differs across runs")
			}
		}
		p.classify()
		failed = failed || p.Fail > 0
		short = short || p.Missing+p.CutOff > 0 || p.Skip > 0 && p.Pass > 0
		for _, s := range p.Tests {
			s.classify()
			if s.Status == "passed" && len(seeds) != rep.Runs {
				rep.OrderWarning = true
			}
			if s.Missing > 0 {
				rep.warn("test sets differ")
			}
			failed = failed || s.Fail > 0
			if s.Status != "always skipped" {
				ran = ran || s.Trials > 0
				s.GateShort = rate > 0 && Catch(s.Trials, rate) < .95
				short = short || s.Status != "passed" || s.Trials == 0 || s.GateShort
			}
		}
		for _, r := range p.Runs {
			if r == nil {
				continue
			}
			if !r.OK() {
				for name := range p.Tests {
					if o := r.tests[name]; o == nil || o.open || o.restarted {
						r.Hidden = append(r.Hidden, name)
					}
				}
				sort.Strings(r.Hidden)
			}
			r.tests = nil
		}
	}
	sort.Strings(rep.Warnings)
	switch {
	case failed:
		rep.ExitCode = 1
		rep.Reason = "failure"
	case short || !ran:
		rep.ExitCode = 3
		rep.Reason = "insufficient evidence"
	default:
		rep.Reason = "passed"
	}
}
