# flakeodds

flakeodds repeats Go tests or reads saved runs. It shows which tests failed
and how likely repeated runs were to catch an intermittent failure.

## Quick start

Use Go 1.18 or newer with Go's bin directory on your PATH. Run flakeodds
from your module. Put flakeodds options first, then Go's.

```sh
go install github.com/Trenyx/flakeodds/cmd/flakeodds@latest
flakeodds run -n 10 -shuffle=on ./...
```

## Try a saved example

Read four shuffled runs from a flakeodds checkout. TestRead failed
whenever TestWrite ran first. The command exits 1 even though the last
run passed.

```sh
go build -o ./flakeodds ./cmd/flakeodds
./flakeodds read testdata/order/*.jsonl
```

```text
4 runs, 2 tests

FLAKY  order.TestRead  failed 2 of 4 (runs 1, 3)
    order_test.go:10: unexpected write
PASSED 1 test, 4 of 4 runs

What 4 passes are worth, per test:
  a test failing 1 time in 10  would have shown up 34% of the time
  a test failing 1 time in 100 would have shown up 4% of the time
For 95% at 1 in 10, use 29 runs.
This assumes independent runs and a constant failure rate.
Exit 1: failure.
```

## Check a fix

Suppose TestParse failed twice in ten runs. After a fix, try to catch
a failure that still happens once in ten runs. That rate is a guess, and
flakeodds tells you when it needs more runs. For an order-dependent bug,
include the tests that can trigger it.

```sh
flakeodds run -n 29 -catch 10% -shuffle=on -run '^TestParse$' ./...
```

## Use it in CI

At a 10% failure rate, 29 independent trials give you a 95% chance of
seeing at least one failure. Add this GitHub Actions step after checkout
and Go setup.

```yaml
- name: Check repeated runs
  run: |
    go install github.com/Trenyx/flakeodds/cmd/flakeodds@v0.1.0
    flakeodds run -n 29 -catch 10% -markdown -shuffle=on ./... >> "$GITHUB_STEP_SUMMARY"
```

The gate applies to each test except those always skipped. Use `-quiet`
to suppress progress on stderr. For [structured results](docs/json.md),
replace `-markdown` with `--json`. Only the CLI and JSON schema are stable.

The first applicable exit code wins.

| Code | Meaning |
|---|---|
| 2 | Invalid arguments, unreadable input, command error or interruption. |
| 1 | A test, package or build failed at least once. |
| 3 | No failure, but missing or incomplete results, intermittent skips, cached-only results, no tests or a missed gate. |
| 0 | No failure and enough evidence for any requested gate. |

## Save and replay

```sh
runs=$(mktemp -d)
flakeodds run -n 3 -save "$runs" -shuffle=on ./...
flakeodds read --json "$runs"/*.jsonl
flakeodds read - < "$runs/000001.jsonl"
```

By default, `run` calls `go test -json -count=1` ten times in sequence.
flakeodds controls Go's `-json` and `-count` flags. Arguments after `-args`
go to the test binary. If no package builds on the first run, the series
stops there.

Save one run per file. The runner never overwrites recordings. The reader
processes files in argument order and rejects byte-identical copies.
Saved files may contain secrets.

## What the numbers mean

If a test has a fixed failure probability *p*, the chance of seeing at
least one failure in *n* independent trials is **1 − (1 − p)ⁿ**. At one
failure in a hundred, twenty runs would still miss it about 82% of the
time. Shared state, hardware or inputs can make runs dependent.

A trial needs an uncached pass or failure. A pass counts only if the
package finished. Repeats in one file, including `-count` and `-cpu`, count
as one trial at most. A pass and a failure in the same file still count
as flaky. The passed group uses the lowest trial count among its tests.

## Limits

- The reader knows only names it has seen. A panic may hide tests in every
  recording. Filters and generated names can change the set, and recordings
  cannot establish that the code stayed the same.
- Examples, fuzz seeds and subtests count separately. The report folds
  parents that failed only alongside failing children and shows up to ten
  rows per group. JSON keeps all names. A failing benchmark can fail the
  package, but benchmarks earn no trials.
- Damaged lines can hide evidence. A recording cut off cleanly between
  packages looks complete, so check that go test finished before trusting a
  saved file. Ordinary output can imitate cache, race,
  timeout and panic messages. An excerpt cannot establish the cause.
- On Unix, Ctrl-C and SIGTERM stop the process group. Detached children
  can escape. On Windows the runner can kill Go directly, but descendants
  may survive. Only Linux has been tested.

## Other tools

- [testrig](https://github.com/smartcontractkit/testrig) is the closest
  tool. It estimates failure-rate ranges and compares runs before and after a change.
- [teststat](https://github.com/vearutop/teststat) finds slow, racy and
  flaky tests in saved recordings.
- Use [gotestsum](https://github.com/gotestyourself/gotestsum) to retry failed
  tests until they pass or attempts run out.
- Choose [stress](https://pkg.go.dev/golang.org/x/tools/cmd/stress) or
  [flakestress](https://pkg.go.dev/github.com/bradfitz/flakestress) to run a
  test binary repeatedly to provoke failures.
- Try [pass-rate](https://dev.to/rcortez056/one-green-run-proves-almost-nothing-4f20)
  for the same idea in Python with any command.
- Consider [Datadog](https://docs.datadoghq.com/tests/flaky_tests/early_flake_detection/)
  if you want a paid service that retries new tests up to ten times.
