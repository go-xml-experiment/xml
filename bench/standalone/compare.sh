#!/bin/sh
set -eu
raw=${1:-bench/standalone/results-darwin-arm64-go1.27.2.txt}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
for engine in stdlib v1 root xmltext; do
	{
		head -n 2 "$raw"
		awk -v engine="$engine" 'index($1, "/" engine "-") { gsub("/" engine "-", "-"); print }' "$raw"
	} > "$tmp/$engine.txt"
done
cd "$tmp"
benchstat stdlib.txt v1.txt root.txt xmltext.txt
