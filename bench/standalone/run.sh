#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
out=${1:-bench/standalone/results.txt}
mkdir -p "$(dirname "$out")"
export GOTOOLCHAIN=${GOTOOLCHAIN:-local}
go test ./bench/standalone -run '^TestStandaloneEquivalence$' -count=1
go test ./bench/standalone -run '^$' -bench 'Benchmark(Token|Unmarshal|Marshal)$' -benchmem -benchtime=150ms -count=10 > "$out"
go version >> "$out"
cat "$out"
