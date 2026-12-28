# Working on flakeodds

The module targets Go 1.18 and uses the standard library. To install from a
checkout, run `go install ./cmd/flakeodds`. Only the command line and JSON schema
are stable interfaces. The reader lives in `internal/flakeodds`.

```sh
export GOMAXPROCS=2 GOFLAGS=-p=2
gofmt -w .
go vet ./...
go test -race ./...
go test -fuzz=FuzzRead -fuzztime=60s -parallel=1 ./internal/flakeodds
```

Keep failing fuzz inputs under `internal/flakeodds/testdata/fuzz/FuzzRead`.
The command tests compare the JSON example to real output. Linux tests send SIGINT and
SIGTERM to the runner and check the PID of its sleeping test child.

## Recordings

Run `sh testdata/record.sh` on Linux with Go 1.27 or newer and race support.
Ordinary tests read the checked-in streams and need no recent toolchain.
Add cases to the expected results in `internal/flakeodds/cases_test.go`.
Keep deliberate failures under testdata so normal package discovery skips them.

The script uses trimpath and removes local directory and CPU names. Inspect
the diff before sharing. Times, stack traces and goroutine order vary.
Keep every timing outcome, including a series with no change in verdict.

## Stream measurement

Measured on Linux amd64 with Go 1.27.5 using Python 3 and GNU time.

| Input | Bytes | Peak RSS |
|---|---:|---:|
| One file with 80,000 output events | 331,360,079 | 10,064 KiB |
| 40 files with 2,500 passing tests each and four log lines per test | 107,235,390 | 31,676 KiB |

```sh
go build -o ./flakeodds ./cmd/flakeodds
sh testdata/memory.sh ./flakeodds
```
