#!/bin/sh
# Run from a Linux filesystem in WSL. The same suite runs on native arm64.
set -eu
cd "$(dirname "$0")/../.."
export GOTOOLCHAIN=${GOTOOLCHAIN:-go1.28rc1}
avx512=false
if [ "${1:-}" = --avx512 ]; then
  avx512=true
  shift
  if [ "$(go env GOARCH)" != amd64 ]; then
    echo "AVX-512 verification requires amd64" >&2
    exit 1
  fi
  export GODEBUG="${GODEBUG:+$GODEBUG,}simd=512"
fi
rounds=${1-3}
case "$rounds" in ''|0*|*[!0-9]*) echo "Usage: $0 [--avx512] [positive round count]" >&2; exit 2;; esac
if [ "$#" -gt 1 ]; then echo "Too many arguments" >&2; exit 2; fi
mkdir -p bench/out
out=$(mktemp -d "$PWD/bench/out/simd.XXXXXX")
echo "Results: $out"
export XML_BENCH_STAX="$out/runtime-comparison-16mib.xml"
{
  go version
  git rev-parse HEAD 2>/dev/null || true
  echo "AVX-512 required: $avx512"
  go env -json GOOS GOARCH GOAMD64 GOARM64 GOEXPERIMENT
  uname -srm
  if [ -r /proc/cpuinfo ]; then
    grep -m1 '^model name' /proc/cpuinfo || true
    grep -m1 '^flags' /proc/cpuinfo || true
  fi
  go list -f '{{.GoFiles}}' ./xmltext
  go list -tags=xmlnosimd -f '{{.GoFiles}}' ./xmltext
} > "$out/environment.txt"
cat "$out/environment.txt"
sh bench/check-simd.sh
go test -count=1 -v -run '^TestSIMDTextWidth$' ./xmltext >> "$out/environment.txt"
grep 'SIMD vector width' "$out/environment.txt"
if [ "$avx512" = true ] && ! grep -q 'SIMD vector width: 64 bytes$' "$out/environment.txt"; then
  echo "Go did not select 64-byte vectors. AVX-512 was not verified." >&2
  exit 1
fi
python3 bench/wsl/corpus.py "$XML_BENCH_STAX" > "$out/inputs.txt"
for tag in xmlnosimd ''; do
  echo "Testing ${tag:-default} build"
  if ! go test -count=1 -tags="$tag" ./... > "$out/test-${tag:-default}.txt" 2>&1; then
    cat "$out/test-${tag:-default}.txt" >&2
    exit 1
  fi
done
sh bench/simdmatrix.sh "$out" "$rounds" > "$out/summary.md"
test -s "$out/summary.md"
cat "$out/summary.md"
(cd "$out" && tar -czf results.tar.gz ./*.json ./*.txt summary.md)
echo "Results archive: $out/results.tar.gz"
