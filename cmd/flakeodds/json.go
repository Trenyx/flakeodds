package main

import odds "github.com/Trenyx/flakeodds/internal/flakeodds"

type reportJSON struct {
	Schema     int                    `json:"schema"`
	Runs       int                    `json:"runs"`
	Ignored    []int                  `json:"ignored_lines"`
	Incomplete []int                  `json:"incomplete"`
	Warnings   []string               `json:"warnings"`
	Exit       int                    `json:"exit_code"`
	Reason     string                 `json:"reason"`
	Stopped    bool                   `json:"stopped_early"`
	Gate       float64                `json:"gate_rate"`
	Packages   map[string]packageJSON `json:"packages"`
}

type packageJSON struct {
	countsJSON
	Runs  []runJSON             `json:"runs"`
	Tests map[string]countsJSON `json:"tests"`
}

type runJSON struct {
	Result      string   `json:"result"`
	FailedBuild string   `json:"failed_build"`
	Cached      bool     `json:"cached"`
	Race        bool     `json:"race_output"`
	TestFailure bool     `json:"test_failure"`
	Hidden      []string `json:"hidden"`
	Output      string   `json:"output"`
}

type countsJSON struct {
	Status    string  `json:"status"`
	Pass      int     `json:"pass"`
	Fail      int     `json:"fail"`
	Skip      int     `json:"skip"`
	CutOff    int     `json:"cut_off"`
	Missing   int     `json:"missing"`
	Trials    int     `json:"trials"`
	Failures  []int   `json:"failing_runs"`
	Cuts      []int   `json:"cut_runs"`
	Catch10   float64 `json:"catch_10"`
	Catch1    float64 `json:"catch_1"`
	Output    string  `json:"output"`
	GateShort bool    `json:"gate_short"`
}

func array[T any](a []T) []T {
	if a == nil {
		return []T{}
	}
	return a
}

func counts(s *odds.Summary) countsJSON {
	return countsJSON{
		Status: s.Status, Pass: s.Pass, Fail: s.Fail, Skip: s.Skip,
		CutOff: s.CutOff, Missing: s.Missing, Trials: s.Trials,
		Failures: array(s.FailingRuns), Cuts: array(s.CutRuns),
		Catch10: odds.Catch(s.Trials, .1), Catch1: odds.Catch(s.Trials, .01),
		Output: s.Output, GateShort: s.GateShort,
	}
}

func export(r *odds.Report) reportJSON {
	out := reportJSON{
		Schema: 1, Runs: r.Runs, Ignored: array(r.IgnoredLines), Incomplete: array(r.Incomplete), Warnings: array(r.Warnings),
		Exit: r.ExitCode, Reason: r.Reason, Stopped: r.Stopped, Gate: r.GateRate,
		Packages: map[string]packageJSON{},
	}
	if r.ExitCode == 2 {
		return out
	}
	for path, p := range r.Packages {
		pkg := packageJSON{countsJSON: counts(&p.Summary), Tests: map[string]countsJSON{}, Runs: make([]runJSON, len(p.Runs))}
		for i, v := range p.Runs {
			if v == nil {
				pkg.Runs[i] = runJSON{Result: "missing", Hidden: []string{}}
				continue
			}
			pkg.Runs[i] = runJSON{
				Result: v.Result, FailedBuild: v.FailedBuild, Cached: v.Cached, Race: v.RaceOutput,
				TestFailure: v.TestFailure, Hidden: array(v.Hidden), Output: v.Output,
			}
		}
		for name, t := range p.Tests {
			pkg.Tests[name] = counts(t)
		}
		out.Packages[path] = pkg
	}
	return out
}
