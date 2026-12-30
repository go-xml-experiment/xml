#!/bin/sh
# Fail before timing if the two builds would measure the same kernels.
set -eu
cd "$(dirname "$0")/.."
if ! go list -f '{{.GoFiles}}' ./xmltext | grep -Fq 'kernel_simd.go' ||
   ! go list -tags=xmlnosimd -f '{{.GoFiles}}' ./xmltext | grep -Fq 'kernel_scalar.go'; then
  echo "Need Go 1.28+ with default SIMD on amd64 or arm64, and a scalar xmlnosimd build" >&2
  exit 1
fi
