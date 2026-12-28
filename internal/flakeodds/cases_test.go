package flakeodds

import (
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestRecordings(t *testing.T) {
	rep := analyze(t, 0, recording(t, "pass"), recording(t, "fail"), recording(t, "panic"),
		recording(t, "timeout"), recording(t, "broken"))
	a := rep.Packages["demo/a"]
	if len(rep.Packages) != 2 || a.Status != "flaky" || rep.Packages["demo/b"].Tests["TestSame"].Fail != 5 {
		t.Fatal(rep.Packages)
	}
	for i, want := range []struct {
		result string
		hidden []string
	}{
		{"pass", nil}, {"fail", nil}, {"crash", []string{"TestLast"}}, {"timeout", []string{"TestLast", "TestStop"}}, {"build failed", []string{"TestLast", "TestSame", "TestSame/child", "TestSkip", "TestStop"}},
	} {
		r := a.Runs[i]
		if r.Result != want.result || !reflect.DeepEqual(r.Hidden, want.hidden) {
			t.Errorf("run %d: %+v", i+1, r)
		}
	}
	for _, name := range []string{"TestSame", "TestSame/child"} {
		if s := a.Tests[name]; s.Status != "flaky" || s.Missing != 1 || s.Trials != 4 || s.Fail != 1 {
			t.Fatal(s)
		}
	}
	if s := a.Tests["TestStop"]; s.CutOff != 1 || s.Status != "flaky" {
		t.Fatal(s)
	}
}

func analyze(t *testing.T, rate float64, inputs ...string) Report {
	t.Helper()
	var rep Report
	for _, input := range inputs {
		if err := rep.Add(strings.NewReader(input)); err != nil {
			t.Fatal(err)
		}
	}
	rep.Finish(rate)
	return rep
}

const ok = `{"Package":"p","Test":"TestA","Action":"pass"}
{"Package":"p","Action":"pass"}`

func TestEvents(t *testing.T) {
	const start = `{"Package":"p","Test":"TestA","Action":"run"}
`
	for _, tc := range []struct {
		name, input, result string
		code, tests, cut    int
	}{
		{"partial tail", ok + "\n" + `{"Package":`, "pass", 3, 1, 0},
		{"compiler warning", `{"Action":"build-output","ImportPath":"dep","Output":"warning"}
` + ok, "pass", 0, 1, 0},
		{"empty", "", "", 3, 0, 0},
		{"no tests", `{"Package":"p","Action":"skip"}`, "skip", 3, 0, 0},
		{"cut", start + `{"Package":"p","Action":"pa`, "cut off", 3, 1, 1},
		{"CRLF", strings.ReplaceAll(ok, "\n", "\r\n"), "pass", 0, 1, 0},
		{"long", `{"Package":"p","Action":"output","Output":"` + strings.Repeat("a", 2<<20) + `"}
` + ok, "pass", 0, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rep := analyze(t, 0, tc.input)
			if rep.ExitCode != tc.code {
				t.Fatal(rep)
			}
			if tc.input == "" {
				return
			}
			p := rep.Packages["p"]
			if p.Runs[0].Result != tc.result || len(p.Tests) != tc.tests {
				t.Fatal(p)
			}
			if s := p.Tests["TestA"]; s != nil && (s.CutOff != tc.cut || s.Trials != 1-tc.cut) {
				t.Fatal(s)
			}
			if tc.name == "long" && rep.IgnoredLines[0] != 0 {
				t.Fatal(rep)
			}
		})
	}
}

func TestProbability(t *testing.T) {
	for _, tc := range []struct {
		n       int
		p, want float64
	}{
		{0, 1, 0}, {1, 1, 1}, {2, .1, .19}, {3, .5, .875}, {20, .1, .8784233454094307}, {20, .01, .1820930624027691},
	} {
		if got := Catch(tc.n, tc.p); math.IsNaN(got) || math.Abs(got-tc.want) > 1e-14 {
			t.Fatal(tc)
		}
	}
	runs := make([]string, 29)
	for i := range runs {
		runs[i] = ok
	}
	if analyze(t, .1, runs[:28]...).ExitCode != 3 || analyze(t, .1, runs...).ExitCode != 0 {
		t.Fatal("gate boundary")
	}
}

func TestSkip(t *testing.T) {
	skipped := strings.Replace(ok, "pass", "skip", 1)
	if analyze(t, 0, skipped, ok).ExitCode != 3 || analyze(t, 0, skipped, skipped).ExitCode != 3 {
		t.Fatal("insufficient evidence")
	}
}

func TestCache(t *testing.T) {
	cached, cold := recording(t, "cached"), recording(t, "cold")
	if analyze(t, 0, cached, cold).ExitCode != 0 {
		t.Fatal("uncached pass ignored")
	}
	r := analyze(t, .8, cached, cold)
	if s := r.Packages["demo/cpu"].Tests["TestC"]; r.ExitCode != 3 || s.Trials != 1 || !s.GateShort {
		t.Fatal(s)
	}
	const misplaced = `{"Action":"output","Package":"p","Output":"ok  \tp\t0.01s\t(cached)\n"}
`
	if analyze(t, 0, misplaced+ok).Packages["p"].Runs[0].Cached {
		t.Fatal("cache marker outside the time field")
	}
}

func recording(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile("../../testdata/" + file + ".jsonl")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRealEvents(t *testing.T) {
	for _, tc := range []struct {
		file, pkg, result, test, status string
		code, n, trials                 int
		excerpt                         string
	}{
		{"quit", "exit", "cut off", "TestExit", "cut off", 3, 1, 0, ""},
		{"exit", "exit", "fail", "TestExit", "cut off", 1, 1, 0, ""},
		{"fatal", "exit", "fail", "TestExit", "cut off", 1, 1, 0, "connection closed"},
		{"main", "exit", "fail", "TestExit", "passed", 1, 1, 1, ""},
		{"panic", "a", "crash", "TestStop", "failed every time", 1, 4, 1, "a_test.go:"},
		{"timeout", "a", "timeout", "TestStop", "cut off", 1, 4, 0, "test timed out"},
		{"race", "race", "fail", "TestR", "failed every time", 1, 1, 1, "r_test.go:"},
		{"vet", "vet", "build failed", "", "", 1, 0, 0, "wrong type"},
		{"consumer", "consumer", "build failed", "", "", 1, 0, 0, "undefined"},
		{"empty", "empty", "skip", "", "", 3, 0, 0, ""},
		{"cpu", "cpu", "fail", "TestC", "flaky", 1, 1, 1, "four"},
		{"state/twice", "state", "fail", "TestOnce", "flaky", 1, 1, 1, ""},
		{"cached", "cpu", "pass", "TestC", "passed", 3, 1, 0, ""},
		{"mixed", "mixed", "fail", "FuzzEcho/seed#0", "passed", 1, 6, 1, ""},
		{"mixed", "mixed", "fail", "Example", "passed", 1, 6, 1, ""},
		{"mixed", "mixed", "fail", "TestParallel/left", "failed every time", 1, 6, 1, "got 3 orders"},
		{"mixed", "mixed", "fail", "TestParallel/right", "passed", 1, 6, 1, ""},
		{"bench", "cpu", "fail", "", "", 1, 0, 0, "bench broke"},
		{"pass", "a", "pass", "TestSame", "passed", 1, 5, 1, ""},
		{"pass", "b", "fail", "TestSame", "failed every time", 1, 1, 1, "always"},
		{"attr", "attr", "pass", "TestAttr", "passed", 0, 2, 1, ""},
		{"cut", "mixed", "cut off", "TestParallel", "cut off", 3, 1, 0, ""},
	} {
		t.Run(tc.file+"/"+tc.test, func(t *testing.T) {
			rep := analyze(t, 0, recording(t, tc.file))
			pkg := "demo/" + tc.pkg
			if tc.pkg == "state" {
				pkg = "github.com/Trenyx/flakeodds/testdata/state"
			}
			p := rep.Packages[pkg]
			if p == nil || p.Runs[0].Result != tc.result || rep.ExitCode != tc.code || len(p.Tests) != tc.n || rep.IgnoredLines[0] != 0 && tc.file != "cut" {
				t.Fatalf("%+v %+v", rep, p)
			}
			output := p.Runs[0].Output
			if tc.test != "" {
				s := p.Tests[tc.test]
				if s == nil || s.Status != tc.status || s.Trials != tc.trials {
					t.Fatalf("%+v", s)
				}
				output += s.Output
			}
			if !strings.Contains(output, tc.excerpt) || strings.Contains(output, "testing/testing.go") {
				t.Fatal(output)
			}
		})
	}
}

func TestWarnings(t *testing.T) {
	var inputs []string
	for _, file := range []string{"cached", "cpu", "cut", "mixed", "race", "plain", "order/1", "order/2"} {
		inputs = append(inputs, recording(t, file))
	}
	got := analyze(t, 0, inputs...).Warnings
	want := []string{"(cached) in package output counts as zero trials", "damaged recording line", "package sets differ", "race report text differs across runs", "race report text seen", "repeat counts differ", "repeated results in one recording count as one run", "test sets differ"}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	future := analyze(t, 0, recording(t, "attr")+`{"Action":"new","Package":"demo/attr"}`)
	if future.IgnoredLines[0] != 0 || future.ExitCode != 0 {
		t.Fatal(future)
	}
}

func TestPassingLogs(t *testing.T) {
	p := analyze(t, 0, recording(t, "markers")).Packages["demo/markers"]
	r := p.Runs[0]
	if r.Result != "fail" || r.PanicTest != "" || r.RaceOutput || r.Cached || p.Tests["TestCache"].Trials != 1 {
		t.Fatalf("%+v", r)
	}
	if out := p.Tests["TestFail"].Output; !strings.Contains(out, "marked failure") || strings.Contains(out, "noise") {
		t.Fatal(out)
	}
}

func TestPanicEvidence(t *testing.T) {
	const open = `{"Package":"p","Action":"run","Test":"TestB"}
{"Package":"p","Action":"output","Test":"TestB","Output":"goroutine 2 [running]:"}
{"Package":"p","Action":"output","Test":"TestB","Output":"panic: TestB"}
{"Package":"p","Action":"run","Test":"TestA"}
{"Package":"p","Action":"output","Test":"TestA","Output":"panic: TestA"}
`
	const trace = `{"Package":"p","Action":"output","Test":"TestB","Output":"goroutine 7 [running]:"}
`
	for _, tc := range []struct {
		more, name string
		trace      bool
	}{
		{"", "TestA", false},
		{trace, "TestB", true},
		{trace + `{"Package":"p","Action":"pass","Test":"TestB"}
`, "TestA", false},
	} {
		r := analyze(t, 0, open+tc.more+`{"Package":"p","Action":"fail"}`).Packages["p"].Runs[0]
		if r.PanicTest != tc.name || r.Trace != tc.trace || !strings.Contains(r.Output, "panic: "+tc.name) {
			t.Fatalf("%+v", r)
		}
	}
}

func TestLegacyRecordings(t *testing.T) {
	cached := analyze(t, 1, recording(t, "cover-21"))
	for _, pkg := range []string{"cov", "cpu"} {
		p := cached.Packages["ex.com/demo/"+pkg]
		if cached.ExitCode != 3 || !p.Runs[0].Cached || p.Trials != 0 || len(p.Tests) == 0 {
			t.Fatal(p)
		}
		for _, s := range p.Tests {
			if s.Trials != 0 || !s.GateShort {
				t.Fatal(s)
			}
		}
	}
	for _, pkg := range []string{"broken", "missing"} {
		r := analyze(t, 0, recording(t, pkg+"-21"))
		p := r.Packages["ex.com/demo/"+pkg]
		if r.ExitCode != 1 || p.Runs[0].Result != "build failed" || r.Packages["ex.com/demo/good"].Pass != 1 {
			t.Error(r)
		}
	}
}

func TestJoined(t *testing.T) {
	const start = `{"Action":"start","Package":"p"}`
	for _, in := range []string{ok + "\n" + ok, ok + "\n" + start, start + "\n" + start, ok + "\n" + `{"Package":"p","Action":"fail"}`} {
		var r Report
		if err := r.Add(strings.NewReader(in)); err == nil || !strings.Contains(err.Error(), "save each run in its own file") {
			t.Error(in, err)
		}
	}
}

func TestRestart(t *testing.T) {
	const run = `{"Package":"p","Test":"TestA","Action":"run"}
`
	r := analyze(t, 0, run+run+ok)
	if r.ExitCode != 3 || r.Packages["p"].Tests["TestA"].CutOff != 1 {
		t.Fatal(r)
	}
}

func TestDamage(t *testing.T) {
	broken := strings.Replace(recording(t, "broken-21"), " [build failed]", " [build", 1)
	if r := analyze(t, 0, broken); r.ExitCode != 3 || len(r.Incomplete) != 1 {
		t.Error(r)
	}
	for _, piece := range []string{`{}`, `{"Action":""}`, `{"Action":42}`, `{bad`, `Action":"pass"}`, `"Action":"fail","Package":"p"}`, `me":"now","Test":"T"}`} {
		r := analyze(t, 0, piece+"\n"+piece+"\n"+ok)
		if r.ExitCode != 3 || !reflect.DeepEqual(r.Incomplete, []int{1}) {
			t.Error(piece, r)
		}
	}
	if analyze(t, 0, "go: downloading x\n"+ok).ExitCode != 0 {
		t.Fatal("plain text")
	}
}

func TestMainOutput(t *testing.T) {
	for _, pkg := range []string{"p", "other/pkg"} {
		in := `{"Action":"output","Package":"p","Output":"FAIL\t` + pkg + ` [build failed]\n"}
`
		if analyze(t, 0, in+ok).ExitCode != 0 {
			t.Error(pkg)
		}
		if pkg != "p" && analyze(t, 0, in+`{"Package":"p","Action":"fail"}`).Packages["p"].Runs[0].Result != "fail" {
			t.Error(pkg)
		}
	}
}

func TestReleaseLogs(t *testing.T) {
	for _, end := range []string{"pass", "skip"} {
		r := Run{tests: map[string]*observation{}}
		for _, a := range []string{"run", "output", end} {
			r.add(event{Action: a, Test: "T", Output: "large log"})
		}
		if r.tests["T"].output.lines != nil {
			t.Error(end)
		}
	}
}
