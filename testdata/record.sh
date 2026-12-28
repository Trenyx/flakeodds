#!/bin/sh
# leaky-18.jsonl, cover-21.jsonl, broken-21.jsonl and missing-21.jsonl
# come from separate modules and are not regenerated.
# Run from the root with Go 1.27+, a race-enabled toolchain and two CPUs.
set -eu
export GOMAXPROCS=2 GOFLAGS=-p=2
root=$PWD/testdata
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
record() {
    file=$root/$1.jsonl
    shift
    go test -buildvcs=false -trimpath -json "$@" >"$tmp/raw" || test "$?" = 1
    test -s "$tmp/raw"
    sed -e 's/cpu: .*\\n/cpu: redacted\\n/'  -e "s|$PWD/||g" -e "s|$tmp/|tmp/|g" -e "s|$HOME/|home/|g" "$tmp/raw" >"$file"
}
for seed in 1 2 3 4; do
    record order/$seed -count=1 -shuffle=$seed ./testdata/order
done
record repeat -count=1 -shuffle=2 ./testdata/order
record state/twice -count=2 ./testdata/state
cd testdata/demo
for mode in pass fail parent panic timeout broken; do
    MODE=$mode record "$mode" -count=1 -tags="$mode" -timeout=300ms ./a ./b
done
for mode in exit fatal main quit; do
    MODE=$mode record "$mode" -count=1 ./exit
done
for pkg in vet consumer empty mixed markers; do
    record "$pkg" -count=1 "./$pkg"
done
record parallel -count=1 -timeout=300ms ./parallel
record attr -count=1 -artifacts -outputdir="$tmp" ./attr
record cpu -cpu=1,4 -count=1 ./cpu
record bench -bench=. -run='^$' -count=1 ./cpu
record cold -count=1 ./cpu
go test -buildvcs=false -trimpath -json ./cpu >/dev/null
record cached ./cpu
grep -q '(cached)' ../cached.jsonl
record plain -count=1 ./race
record race -race -count=1 ./race
grep -q 'WARNING: DATA RACE' ../race.jsonl
head -c 250 ../mixed.jsonl >../cut.jsonl
for i in 1 2 3 4 5 6 7 8; do
    record timing-$i -count=1 ./timing
done
