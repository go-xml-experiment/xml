# SIMD and scalar validation on darwin/arm64

Go 1.28rc1 on Apple M4, 16-byte vectors, 2026-12-30. The [portable suite](wsl/README.md) ran one round with `sh bench/wsl/run.sh 1` on the working tree based on `3e755f6`. Each cell gives the median time per document from [ten samples](simd-go1.28rc1-darwin-arm64.csv). Throughput gain is scalar time divided by SIMD time minus one.

Each reader matched the [expected event counts and checksums](wsl/expected.tsv). Writer output matched byte for byte and passed the scalar round-trip check. The CSV labels the byte-slice reader `reader` and the buffered reader `reader-stream`.

| input | reader bytes scalar | reader bytes SIMD | SIMD throughput gain | Reader scalar | Reader SIMD | SIMD throughput gain | writer scalar | writer SIMD | SIMD throughput gain |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| ASCII1MiB | 0.649 ms | 0.562 ms | +15.5% | 0.804 ms | 0.711 ms | +13.1% | 0.179 ms | 0.113 ms | +58.9% |
| EntityHeavy1MiB | 1.199 ms | 1.182 ms | +1.5% | 1.398 ms | 1.346 ms | +3.9% | 0.825 ms | 0.694 ms | +18.8% |
| KoreanUTF81MiB | 0.946 ms | 0.601 ms | +57.4% | 0.998 ms | 0.730 ms | +36.6% | 0.966 ms | 0.898 ms | +7.5% |
| Mixed1MiB | 2.238 ms | 2.235 ms | +0.2% | 2.276 ms | 2.327 ms | -2.2% | 1.348 ms | 1.211 ms | +11.3% |
| TagHeavy1MiB | 5.836 ms | 5.844 ms | -0.1% | 5.939 ms | 5.931 ms | +0.1% | 2.532 ms | 2.489 ms | +1.7% |
| runtime-comparison-16mib | 29.246 ms | 29.176 ms | +0.2% | 29.568 ms | 29.554 ms | +0.0% | 17.131 ms | 16.459 ms | +4.1% |

The largest gains were on Korean text input and ASCII output. On the 16 MiB catalog the two readers were within 0.2% of each other. This was a validation run with the scalar build first and other work running on the machine. Use multiple rounds on an idle machine to estimate performance.
