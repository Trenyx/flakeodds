set -eu
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
python3 - "$dir" <<'PY'
from pathlib import Path
import sys
root = Path(sys.argv[1])
with (root / "large").open("wb") as f:
    line=b'{"Package":"p","Action":"output","Output":"'+b'x'*4096+b'"}\n'
    for _ in range(80000):
        f.write(line)
    f.write(b'{"Package":"p","Action":"pass","Test":"TestA"}\n{"Package":"p","Action":"pass"}\n')
for run in range(40):
    with (root / f"{run}.jsonl").open("w") as f:
        for i in range(2500):
            test = '{"Package":"p","Test":"Test%d",' % i
            f.write(test + '"Action":"run"}\n')
            f.write((test + '"Action":"output","Output":"' + 'x'*180 + '"}\n') * 4)
            f.write(test + '"Action":"pass"}\n')
        f.write('{"Package":"p","Action":"pass","Elapsed":%d}\n' % run)
PY
measure() {
    wc -c "$@" | tail -1
    /usr/bin/time -f '%M KiB peak RSS' "$tool" read "$@"
}
tool=$1
measure "$dir/large"
measure "$dir"/*.jsonl
