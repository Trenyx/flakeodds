# JSON schema 1

With `--json`, both commands write one object to stdout and send progress
and diagnostics to stderr. Run numbers start at 1. Empty arrays are `[]`.

`./flakeodds read --json testdata/cold.jsonl` produces this report.

```json
{
  "schema":1,"runs":1,"ignored_lines":[0],"incomplete":[],"warnings":[],
  "exit_code":0,"reason":"passed","stopped_early":false,"gate_rate":0,
  "packages":{
    "demo/cpu":{
      "status":"passed","pass":1,"fail":0,"skip":0,"cut_off":0,"missing":0,
      "trials":1,"failing_runs":[],"cut_runs":[],"catch_10":0.1,"catch_1":0.01,
      "output":"","gate_short":false,
      "runs":[{
        "result":"pass","failed_build":"","cached":false,"race_output":false,
        "test_failure":false,"hidden":[],"output":""
      }],
      "tests":{
        "TestC":{
          "status":"passed","pass":1,"fail":0,"skip":0,"cut_off":0,"missing":0,
          "trials":1,"failing_runs":[],"cut_runs":[],"catch_10":0.1,"catch_1":0.01,
          "output":"","gate_short":false
        }
      }
    }
  }
}
```

## Report

`runs` counts recordings. `ignored_lines` counts damaged or unrecognized
lines per recording, excluding unknown actions. `incomplete` lists runs
with malformed JSON, objects without a nonempty string `Action`, event
fragments or plain `FAIL` lines that cannot be read as build or setup
failures. See `warnings` for details.

`exit_code` and `reason` give the outcome. Discard counts on exit 2.
`stopped_early` means every package failed to build on the first run.
`gate_rate` is the requested fraction, or zero when disabled.

## Packages and tests

`packages` uses import paths. Each package keys `tests` by full name,
including parents and subtests. Packages and tests share these fields.

- `status` is the first applicable classification in this order — `flaky`,
  `cut off`, `not in every run`, `always skipped`, `failed every time`, `passed`.
- `pass`, `fail`, `skip`, `cut_off` and `missing` count recordings with that
  outcome. Counts can overlap when Go repeats a test within one recording.
  If a package is cut off, its test passes count as cut off.
  `failing_runs` and `cut_runs` list the corresponding run numbers.
- `trials` counts uncached recordings with a pass or failure. `catch_10`
  and `catch_1` give detection probabilities from 0 to 1 at assumed rates
  of 10% and 1%. `gate_short` is true for an eligible test below the gate.
- `output` holds a short failure excerpt when available. A parent prefers
  the first run in which it failed independently.

Each package has one `runs` entry per recording. Its `result` is `pass`,
`skip`, `fail`, `build failed`, `crash`, `timeout`, `cut off` or `missing`.
`failed_build` identifies the failing build when known. Ordinary logs can
imitate the markers for `cached`, `race_output`, `crash` and `timeout`.

`test_failure` records whether a test failed. `hidden` lists known tests
that were absent or unfinished during a package problem. `output` holds
the package excerpt.
