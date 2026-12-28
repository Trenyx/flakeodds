package flakeodds

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestOutcomes(t *testing.T) {
	const testPass = `{"Package":"p","Test":"T","Action":"pass","Elapsed":1}`
	const pass = testPass + "\n" + `{"Package":"p","Action":"pass"}`
	const fail = `{"Package":"p","Test":"T","Action":"fail","Elapsed":3}
{"Package":"p","Action":"fail"}`
	const skip = `{"Package":"p","Test":"T","Action":"skip"}
{"Package":"p","Action":"pass"}`
	const open = `{"Package":"p","Test":"T","Action":"run"}`
	for _, tc := range []struct {
		a, b, status string
		trials       int
	}{
		{pass, pass, "passed", 2}, {fail, fail, "failed every time", 2}, {pass, fail, "flaky", 2},
		{skip, skip, "always skipped", 0}, {skip, pass, "not in every run", 1},
		{open, pass, "cut off", 1}, {pass, "", "not in every run", 1},
		{testPass + "\n" + fail, skip, "flaky", 1},
		{pass, strings.Replace(pass, "T\"", "T/123\"", 1), "not in every run", 1},
	} {
		rep := analyze(t, 0, tc.a, tc.b)
		s := rep.Packages["p"].Tests["T"]
		if s.Status != tc.status || s.Trials != tc.trials {
			t.Errorf("%+v: %+v", tc, s)
		}
	}
}

func TestNoise(t *testing.T) {
	rep := analyze(t, 0, "noise\n"+strings.Repeat("x", 2<<20)+"\n"+`{"Package":"p","Action":"run","Test":"T"}
{"Action":`)
	if rep.IgnoredLines[0] != 3 || rep.Packages["p"].Status != "cut off" {
		t.Fatal(rep)
	}
}

func FuzzRead(f *testing.F) {
	f.Add([]byte(`{"Package":"p","Action":"fail","Test":"T/child"}`))
	f.Add([]byte("text\n{"))
	f.Fuzz(func(t *testing.T, data []byte) {
		var rep Report
		if err := rep.Add(bytes.NewReader(data)); err != nil {
			return
		}
		rep.Finish(0)
		if _, err := json.Marshal(rep); err != nil {
			t.Fatal(err)
		}
		for _, p := range rep.Packages {
			if len(p.Runs) != 1 || p.Status == "" {
				t.Fatal(p)
			}
		}
	})
}

func TestInterleaved(t *testing.T) {
	rep := analyze(t, 0,
		`{"Package":"a","Action":"start"}
{"Package":"b","Action":"start"}
{"Package":"a","Action":"run","Test":"T"}
{"Package":"a","Action":"pause","Test":"T"}
{"Package":"b","Action":"pass","Test":"T","Elapsed":2}
{"Package":"b","Action":"pass"}
{"Package":"a","Action":"cont","Test":"T"}
{"Package":"a","Action":"pass","Test":"T","Elapsed":3}
{"Package":"a","Action":"pass"}`,
		`{"Package":"a","Action":"pass","Test":"T","Elapsed":1}
{"Package":"a","Action":"pass"}`,
	)
	a, b := rep.Packages["a"], rep.Packages["b"]
	if a.Status != "passed" || b.Status != "not in every run" || b.Runs[1] != nil || b.Tests["T"].Trials != 1 {
		t.Fatal(a, b)
	}
}
