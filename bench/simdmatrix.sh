#!/bin/sh
# Compare scalar and default SIMD builds on Go 1.28+ (amd64 or arm64).
# usage: bench/simdmatrix.sh OUTDIR [rounds]   (env XML_BENCH_STAX = 16 MiB file)
set -e
cd "$(dirname "$0")/.."
OUT=${1:?outdir}; ROUNDS=${2:-3}
case "$ROUNDS" in ''|0*|*[!0-9]*) echo "Expected a positive round count" >&2; exit 2;; esac
sh bench/check-simd.sh
mkdir -p "$OUT"
tmp=$(mktemp -d "$OUT/verify.XXXXXX")
trap 'rm -f "$tmp/scalar.xml" "$tmp/simd.xml"; rmdir "$tmp"' EXIT
go build -tags=xmlnosimd -o "$OUT/gobench-scalar" ./bench/gobench
go build -tags=xmlnosimd -o "$OUT/gowriter-scalar" ./bench/gowriter
go build -o "$OUT/gobench-simd" ./bench/gobench
go build -o "$OUT/gowriter-simd" ./bench/gowriter
set -- bench/corpus/*MiB.xml
if [ -n "${XML_BENCH_STAX:-}" ]; then set -- "$@" "$XML_BENCH_STAX"; fi
r=1
while [ $r -le "$ROUNDS" ]; do
  for f in "$@"; do
    b=$(basename "$f" .xml)
    echo "Round $r/$ROUNDS $b" >&2
    if [ $((r % 2)) = 1 ]; then order="scalar simd"; else order="simd scalar"; fi
    for v in $order; do
      "$OUT/gobench-$v" xmltext "$f" 3 10 memory > "$OUT/reader-$v-$b-$r.json"
      "$OUT/gobench-$v" xmltext-reader "$f" 3 10 memory > "$OUT/reader-stream-$v-$b-$r.json"
      "$OUT/gowriter-$v" xmltext "$f" 3 10 "$tmp/$v.xml" > "$OUT/writer-$v-$b-$r.json"
    done
    cmp "$tmp/scalar.xml" "$tmp/simd.xml"
    "$OUT/gowriter-scalar" verify "$f" "$tmp/simd.xml" >/dev/null
  done
  r=$((r+1))
done
python3 - "$OUT" "$ROUNDS" "$@" <<'PY'
import json,os,statistics,sys
out,rounds,files=sys.argv[1],int(sys.argv[2]),sys.argv[3:]
expected = {}
with open('bench/wsl/expected.tsv') as manifest:
    for line in manifest:
        name, count, checksum, _ = line.split()
        expected[name] = (int(count), int(checksum))

def med(p):
    with open(p) as raw:
        samples = json.load(raw)['samples']
    if len(samples) != 10 or any(s['seconds'] <= 0 for s in samples):
        sys.exit(f'Invalid samples: {p}')
    if kind != 'writer':
        for sample in samples:
            value = sample['events'], sample['checksum']
            if expected.setdefault(b, value) != value:
                sys.exit(f'Reader events or checksum mismatch: {p}')
    return statistics.median(s['seconds'] for s in samples)

print('| input | reader bytes scalar | reader bytes SIMD | SIMD throughput gain | Reader scalar | Reader SIMD | SIMD throughput gain | writer scalar | writer SIMD | SIMD throughput gain |')
print('|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|')
for f in files:
    b=os.path.basename(f)[:-4]; row=[b]
    for kind in ('reader','reader-stream','writer'):
        sc=[med(os.path.join(out,f'{kind}-scalar-{b}-{r}.json')) for r in range(1,rounds+1)]
        sm=[med(os.path.join(out,f'{kind}-simd-{b}-{r}.json')) for r in range(1,rounds+1)]
        gain=(statistics.median(sc)/statistics.median(sm)-1)*100
        row+= [f"{statistics.median(sc)*1e3:.3f} ms",f"{statistics.median(sm)*1e3:.3f} ms",f"{gain:+.1f}%"]
    print('| '+' | '.join(row)+' |')
PY
