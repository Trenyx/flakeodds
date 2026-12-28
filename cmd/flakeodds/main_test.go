package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	odds "github.com/Trenyx/flakeodds/internal/flakeodds"
)

func buildTool(t *testing.T, dir string) string {
	t.Helper()
	bin := filepath.Join(dir, "tool")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.Command("go", "build", "-buildvcs=false", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return bin
}

func TestCommand(t *testing.T) {
	dir := t.TempDir()
	bin := buildTool(t, dir)
	check := func(code int, want, input string, args ...string) string {
		t.Helper()
		cmd := exec.Command(bin, args...)
		cmd.Stdin = strings.NewReader(input)
		var out, diag bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &diag
		cmd.Run()
		for _, line := range strings.Split(out.String()+"\n"+diag.String(), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "::") || strings.Contains(line, "##[") {
				t.Errorf("workflow command: %s", line)
			}
		}
		if code == 2 && strings.Contains(want, "for help.") && strings.Count(diag.String(), "\n") != 2 {
			t.Error(diag.String())
		}
		if len(args) > 0 && args[0] == "run" && strings.Contains(strings.Join(args, " "), "-quiet") && diag.Len() != 0 {
			t.Fatal(diag.String())
		}
		if cmd.ProcessState.ExitCode() != code || !strings.Contains(out.String()+diag.String(), want) {
			t.Errorf("%v: %v %s %s", args, cmd.ProcessState, out.String(), diag.String())
		}
		if want == "Exit codes" && code == 0 && diag.Len() != 0 {
			t.Fatal(diag.String())
		}
		return out.String()
	}
	for _, args := range [][]string{{"help"}, {"-h"}, {"run", "-h"}, {"read", "-h"}} {
		help := check(0, "Exit codes", "", args...)
		for _, term := range []string{"flakeodds run", "flakeodds read", "-n ", "-save", "-catch", "-quiet", "-json", "-markdown"} {
			if !strings.Contains(help, term) {
				t.Fatalf("%v missing %s", args, term)
			}
		}
	}
	for _, args := range [][]string{{"--version"}, {"bad"}, {"read"}, {"run", "-n", "0"}, {"read", "-bad"}} {
		if out := check(2, "Run flakeodds -h for help.", "", args...); out != "" {
			t.Fatal(out)
		}
	}
	check(2, "Exit codes", "")
	check(2, "change directory first", "", "run", "-C=.")
	check(2, "change directory first", "", "run", "--C", ".")
	check(2, "missing", "", "read", "missing##[error]")
	const data = "../../testdata/"
	leak := check(1, "package crashed while TestBystander was running", "", "read", data+"leaky-18.jsonl")
	if strings.Contains(leak, "Bystander panicked") || !strings.Contains(leak, "created by ex.com/demo/leaky.TestLeaky") {
		t.Error(leak)
	}
	check(1, "two/v2.T", `{"Package":"ex.com/same/two/v2","Test":"T","Action":"fail"}
{"Package":"ex.com/same/two/v2","Action":"fail"}`, "read", "-")
	const orderNote = "failures that depend on test order may not show up"
	check(0, orderNote, "", "read", data+"cold.jsonl")
	seed := data + "order/2.jsonl"
	check(0, orderNote, "", "read", seed, data+"repeat.jsonl")
	rawSeed, err := os.ReadFile(seed)
	if err != nil {
		t.Fatal(err)
	}
	plain := strings.Replace(string(rawSeed), "-test.shuffle 2", "", 1)
	check(0, orderNote, plain, "read", seed, "-")
	other := strings.ReplaceAll(string(rawSeed), "/order", "/other")
	check(0, orderNote, plain+other, "read", "-")
	if out := check(0, "PASSED", string(rawSeed)+other, "read", "-"); strings.Contains(out, orderNote) {
		t.Error(out)
	}
	check(3, "The weakest had 0", "", "read", "-catch", "100%", data+"quit.jsonl")
	check(1, "enough runs", "", "read", "-catch", "100%", data+"order/1.jsonl")
	check(3, "enough runs", "{bad", "read", "-catch", "100%", data+"cold.jsonl", "-")
	short := check(3, "needs 299 runs", "", "read", "-catch", "1%", data+"cold.jsonl")
	if !strings.Contains(short, "had 1") || strings.Contains(short, "For 95%") {
		t.Error(short)
	}
	save := filepath.Join(dir, "saved")
	check(0, "Exit 0: no failure seen in 2 runs", "", "run", "-save", save, "-n", "2", "-run", "TestOnce", data+"state")
	file := filepath.Join(save, "000001.jsonl")
	for _, rate := range []string{"7%", "14%", "29%", "0.07%", "2.5%"} {
		check(3, "gate at "+rate+" not met", "", "read", "-catch", rate, file)
	}
	if out := check(0, "gate at 100% met", "", "read", "-catch", "100%", file); strings.Contains(out, "For 95%") {
		t.Error(out)
	}
	missing := check(3, "Exit 3: no failure seen in 2 runs", "", "read", data+"attr.jsonl", data+"cold.jsonl")
	if !strings.Contains(missing, "attr  run 2 (2 tests)") || strings.Contains(missing, "NOT IN EVERY RUN") {
		t.Fatal(missing)
	}
	check(1, "flag provided but not defined: -badflag", "", "run", "-n", "1", data+"state", "-args", "-badflag")
	check(0, "    PASSED", "", "run", "-n", "1", "-catch", "100%", "-markdown", "-shuffle=on", data+"state")
	check(1, "unexpected write", "", "run", "-n", "1", "-shuffle=1", data+"order")
	mixed := check(1, "runs 1, 3", "", "read", data+"order/1.jsonl", data+"order/2.jsonl", data+"order/3.jsonl")
	if strings.Contains(mixed, "test order may") || !strings.Contains(mixed, "FLAKY  order.TestRead") || !strings.Contains(mixed, "PASSED 1 test") {
		t.Fatal(mixed)
	}
	check(1, "repeated results", "", "read", data+"state/twice.jsonl")
	check(2, "controlled", "", "run", ".", "-count=3")
	check(2, "controlled", "", "run", ".", "-json")
	check(3, "damaged recording", "{broken", "read", "-")
	check(2, "empty recording", "", "read", "-")
	check(2, "go test -json", "=== RUN TestA\n", "read", data+"state/twice.jsonl", "-")
	check(2, "missing", "", "read", data+"state/twice.jsonl", "missing")
	hostile := " ::warning::oops\n##[error]a|\x60\n\x1b[2J<script>\u202e"
	event := func(action string) string {
		b, _ := json.Marshal(map[string]string{"Package": "p", "Test": hostile, "Action": action, "Output": hostile})
		return string(b) + "\n"
	}
	input := event("run") + event("output") + event("fail") + `{"Package":"p","Action":"fail"}`
	var decoded reportJSON
	raw := check(1, "schema", input, "read", "--json", "-")
	if json.Unmarshal([]byte(raw), &decoded) != nil || decoded.Packages["p"].Tests[hostile].Fail != 1 {
		t.Error(raw)
	}
	for flag, indent := range map[string]string{"-markdown": "    ", "-markdown=false": ""} {
		out := check(1, "script", input, "read", flag, "-")
		if strings.ContainsAny(out, "\x1b\u202e") ||
			!strings.Contains(out, "\n"+indent+"FAILED EVERY TIME") ||
			!strings.Contains(out, "\n"+indent+"    | ::warning::oops") {
			t.Fatal(out)
		}
	}
	check(2, "run -n 5 -race", "", "run", "-shuffle=on", "-n", "5", "./x")
	check(0, "PASSED", "", "run", "-quiet", "-n", "1", data+"state", "-args", "opaque", "-C", "-count", "-json", "-n")
	out := check(1, "got 3 orders, want 4", "", "read", data+"mixed.jsonl")
	if strings.Count(out, "FAILED EVERY TIME") != 1 || !strings.Contains(out, "[shortened]") {
		t.Fatal(out)
	}
	for _, tc := range []struct{ file, label, cause string }{
		{"timeout", "PACKAGE TIMEOUT", "run 2: package timed out"},
		{"panic", "PACKAGE CRASH", "after TestStop panicked"},
	} {
		raw, err := os.ReadFile(data + tc.file + ".jsonl")
		if err != nil {
			t.Fatal(err)
		}
		// Older Go recordings don't have OutputType.
		legacy := strings.NewReplacer(`,"OutputType":"frame"`, "", `,"OutputType":"error"`, "").Replace(string(raw))
		for _, input := range []string{string(raw), legacy} {
			if got := check(1, tc.label, input, "read", data+"pass.jsonl", "-"); !strings.Contains(got, tc.cause) {
				t.Fatal(got)
			}
		}
	}
	// Non-verbose test2json can omit the run event before a failure.
	const panicLog = `{"Package":"p","Action":"output","Test":"TestPanic","Output":"--- FAIL: TestPanic (0.00s)\n"}
{"Package":"p","Action":"output","Test":"TestPanic","Output":"panic: oops [recovered]\n"}
{"Package":"p","Action":"output","Test":"TestPanic","Output":"goroutine 7 [running]:\n"}
{"Package":"p","Action":"fail","Test":"TestPanic"}
{"Package":"p","Action":"fail"}`
	check(1, "PACKAGE CRASH", panicLog, "read", "-")
	check(1, "CRASH TEXT", strings.Replace(panicLog, "goroutine 7 [running]:", "", 1), "read", "-")
	check(1, "timeout text in package output", `{"Package":"p","Action":"run","Test":"Test"}
{"Package":"p","Action":"output","Test":"Test","Output":"panic: test timed out after 1s\n"}
{"Package":"p","Action":"fail"}`, "read", "-")
	for _, flag := range []string{"-json=false", "-json"} {
		read := func() string { return check(1, "panic: test timed out", "", "read", flag, data+"parallel.jsonl") }
		want := read()
		if strings.Contains(want, "simulated") {
			t.Fatal(want)
		}
		for i := 0; i < 50; i++ {
			if got := read(); got != want {
				t.Fatalf("%s changed on replay:\n%s\n%s", flag, want, got)
			}
		}
	}
	check(1, "parent failure", "", "read", data+"fail.jsonl", data+"parent.jsonl")
	vet, err := os.ReadFile(data + "vet.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(dir, "copy.jsonl")
	if err := os.WriteFile(copyPath, vet, 0600); err != nil {
		t.Fatal(err)
	}
	check(2, "duplicate recording "+copyPath+" (first seen in "+data+"vet.jsonl)", "", "read", data+"vet.jsonl", copyPath)
	check(2, "duplicate recording - (first seen in "+data+"vet.jsonl)", string(vet), "read", data+"vet.jsonl", "-")
	if out := check(1, "PACKAGE BUILD FAILED vet  runs 1, 2", string(vet)+"\n", "read", data+"vet.jsonl", "-"); strings.Contains(out, orderNote) {
		t.Fatal(out)
	}
	doc, err := os.ReadFile("../../docs/json.md")
	if err != nil {
		t.Fatal(err)
	}
	example := strings.Split(string(doc), "```")[1]
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(strings.TrimPrefix(example, "json"))); err != nil {
		t.Fatal(err)
	}
	if got := check(0, "schema", "", "read", "--json", data+"cold.jsonl"); strings.TrimSpace(got) != compact.String() {
		t.Fatal(got)
	}
	if runtime.GOOS != "windows" {
		// Old Go writes compiler errors separately from plain FAIL lines.
		script := `#!/bin/sh
echo '::warning::undefined name ##[error]' >&2
/bin/cat ../../testdata/broken-21.jsonl
exit 1
`
		if err := os.WriteFile(filepath.Join(dir, "go"), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir)
		check(1, "undefined name", "", "run", "-n", "1")
	}
	t.Setenv("PATH", dir+"/absent")
	check(2, "go test", "", "run", "-n", "1")
}

func TestNeeded(t *testing.T) {
	for rate, want := range map[float64]string{1: "1 run", .95: "1 run", .949999: "2 runs", .1: "29 runs", .01: "299 runs"} {
		if got := needed(rate); got != want {
			t.Errorf("%g: %s", rate, got)
		}
	}
}

func TestPercent(t *testing.T) {
	for value, want := range map[float64]string{
		odds.Catch(28, .1): "94.8%", odds.Catch(298, .01): "94.9%", .95: "95%",
		.878: "88%", .182: "18%", .9999: ">99%", .0001: "<1%",
	} {
		if percent(value) != want {
			t.Errorf("%g: got %s, want %s", value, percent(value), want)
		}
	}
}
