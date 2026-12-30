# XML reader comparison on Go 1.28rc1

Apple M4, darwin/arm64, 2026-12-30. Working tree at d760587 with the portable SIMD kernels. [Sample times in milliseconds](reader-go1.28rc1-darwin-arm64.csv).

## In-memory parsing across runtimes

Median milliseconds per document, lower is faster. All consumers read names, attributes and text and compute the same checksum. Input loading is outside the timer.

| Input | xmltext bytes | Reader | Streaming text | Woodstox | Frozen Go XML | quick-xml | stax-xml | Go stdlib |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| ASCII1MiB | 0.601 | 0.739 | 0.736 | 1.499 | 6.151 | 0.517 | 8.408 | 5.739 |
| EntityHeavy1MiB | 1.479 | 1.631 | 1.646 | 1.296 | 9.954 | 3.334 | 25.343 | 9.868 |
| KoreanUTF81MiB | 0.932 | 1.042 | 1.018 | 1.231 | 5.918 | 0.883 | 3.887 | 5.730 |
| Mixed1MiB | 2.324 | 2.377 | 2.298 | 3.041 | 10.789 | 2.756 | 13.217 | 10.867 |
| TagHeavy1MiB | 5.910 | 5.978 | 5.947 | 6.566 | 19.660 | 5.088 | 17.812 | 19.903 |
| runtime-comparison-16mib | 29.726 | 30.204 | 30.108 | 43.022 | 169.494 | 29.365 | 167.175 | 169.615 |

The three xmltext columns use Go 1.28rc1 with SIMD enabled. They use a byte slice, a buffered reader, and a buffered reader with incremental text consumption respectively. The version of crossrt.sh used for this run labeled the frozen internal/legacyxml implementation as encoding/xml. The final column measures the actual Go 1.28rc1 standard library separately.

## Effect of SIMD on xmltext byte input

Times are medians of three process medians in milliseconds. Throughput gain equals baseline time divided by SIMD time minus one. Each round compares the two Go 1.28rc1 builds. The last column also includes the toolchain change from Go 1.27.5.

| Input | 1.27.5 | 1.28rc1 scalar | 1.28rc1 SIMD | SIMD gain | SIMD gain by round | vs 1.27.5 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| ASCII1MiB | 0.596 | 0.594 | 0.550 | +8.0% | +8.0%, +7.8%, +7.7% | +8.4% |
| EntityHeavy1MiB | 1.402 | 1.346 | 1.366 | -1.5% | -2.1%, -1.8%, +0.7% | +2.6% |
| KoreanUTF81MiB | 0.906 | 0.865 | 0.861 | +0.5% | +0.4%, +0.8%, +0.5% | +5.3% |
| Mixed1MiB | 2.371 | 2.246 | 2.257 | -0.5% | +0.6%, -0.6%, -0.2% | +5.0% |
| TagHeavy1MiB | 5.944 | 5.779 | 5.887 | -1.8% | -2.9%, -1.7%, -0.8% | +1.0% |
| runtime-comparison-16mib | 30.705 | 29.473 | 29.465 | +0.0% | -0.1%, -0.1%, +0.5% | +4.2% |

## Method

- Go 1.28rc1 and Go 1.27.5, Rust 1.100.1 with quick-xml 0.40.1 in release mode, Temurin 25.0.5.1 with Woodstox 6.7.0 and stax2-api 4.2.2, Node.js 26.15.0 with stax-xml 1.2.1.
- Ran `GOTOOLCHAIN=go1.28rc1 sh bench/crossrt.sh "$OUT" 10 3` with XML_BENCH_OUT set to a raw results directory, XML_BENCH_STAX pointing to the original runtime-comparison-16mib.xml and STAX_XML_DIST pointing to the built package entry. The script runs each engine sequentially. Go and Java warm up for at least three parses and one second. Rust and Node warm up for three parses. Each of ten samples averages repeated parses over at least 100 ms.
- For the paired runs, built ./bench/gobench with Go 1.28rc1 both with and without `-tags=xmlnosimd`, and with Go 1.27.5 defaults. Ran `gobench xmltext FILE 3 10 memory` on every input. Rotated the order each round from scalar, SIMD, 1.27.5 to SIMD, 1.27.5, scalar and then 1.27.5, scalar, SIMD.
- For the standard library run, a temporary Go build overlay changed only the import of internal/legacyxml in bench/gobench/main.go to encoding/xml. Ran `gobench legacy FILE 3 10 memory`.
- All 1,020 sample records matched the corresponding Woodstox event count and checksum. This checks the benchmark consumer's output on these six inputs. Small timing differences can reflect host load, warm-up and measurement order. No performance lock was available in this checkout.

## Input verification

| Input | Events | Checksum | SHA-256 |
| --- | ---: | ---: | ---: |
| ASCII1MiB | 3 | 278778319 | c321a8828bcdf01ea3a1c6e1df9d501fbe9954ea18bbb91b4a4a5607afa1c794 |
| EntityHeavy1MiB | 3 | 211498409 | b49f9c8e80099ff5a17d03871fcb6baf80ccf1455f4622e29935a3c8d5acdade |
| KoreanUTF81MiB | 3 | -887343034 | 4a4bf703abf2b140622072eec07793c1f80ada92a408cc214e188c59de69147c |
| Mixed1MiB | 68082 | 441891450 | b1bb5a969456688f5902f0d7065a333407cabce00999d36c876a66f5ae709de5 |
| TagHeavy1MiB | 419426 | -627735422 | 123464244e1b3d81a6d1444e485128fd39f4c33f21536b32792d7ae65c415f29 |
| runtime-comparison-16mib | 967965 | 36104832 | 1285dbb0d198c4c5e579faa626f7ef02b0b279b1182d37d4039f3acb5929d7d4 |
