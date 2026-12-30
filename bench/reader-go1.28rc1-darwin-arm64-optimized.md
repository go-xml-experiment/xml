# XML reader performance after scanner changes on Go 1.28rc1

Apple M4, darwin/arm64, 2026-12-30. Working tree at d760587 with updated text and attribute scanning. [Sample times in milliseconds](reader-go1.28rc1-darwin-arm64-optimized.csv).

Compared with the previous SIMD build, throughput rose 50.1% on KoreanUTF8 and 8.3% on ASCII. EntityHeavy lost 1.7% and was slower in all three rounds. That document reaches its first entity after one text byte, before the new vector loops. The cause of the slowdown remains unresolved.

On the 16 MiB document, throughput rose 2.1% over the previous build. The updated scalar build was 0.6% faster than the updated SIMD build, so this gain cannot be attributed to SIMD alone. Go and Rust both rounded to 549 MiB/s in the separate cross-runtime run.

## In-memory parsing across runtimes

Median milliseconds per document, lower is faster. All consumers read names, attributes and text and compute the same checksum. Input loading is outside the timer.

| Input | xmltext bytes | Reader | Streaming text | Woodstox | Frozen Go XML | quick-xml | stax-xml | Go stdlib |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| ASCII1MiB | 0.508 | 0.640 | 0.642 | 1.374 | 5.869 | 0.517 | 8.403 | 5.791 |
| EntityHeavy1MiB | 1.388 | 1.484 | 1.502 | 1.278 | 9.801 | 3.417 | 25.373 | 9.664 |
| KoreanUTF81MiB | 0.575 | 0.720 | 0.710 | 1.175 | 5.667 | 0.877 | 4.097 | 5.583 |
| Mixed1MiB | 2.195 | 2.245 | 2.241 | 2.956 | 10.810 | 2.734 | 13.198 | 10.891 |
| TagHeavy1MiB | 5.760 | 5.935 | 6.041 | 6.446 | 19.709 | 5.000 | 17.225 | 19.948 |
| runtime-comparison-16mib | 29.128 | 29.661 | 30.092 | 42.807 | 170.316 | 29.169 | 163.739 | 170.155 |

The three xmltext columns use Go 1.28rc1 with SIMD enabled. They use a byte slice, a buffered reader, and a buffered reader with incremental text consumption respectively. The version of crossrt.sh used for this run labeled the frozen internal/legacyxml implementation as encoding/xml. The final column measures the actual Go 1.28rc1 standard library separately.

## Before and after

The previous SIMD binary was built from the working tree immediately before this round of changes. The updated builds include the attribute byte table. The SIMD build also uses full vector loads, scans for the text delimiter and XML special bytes in one pass after 16 plain bytes, and checks common three-byte UTF-8 runs in blocks. The scalar build uses `-tags=xmlnosimd`.

Times are medians of three process medians in milliseconds using byte input. Throughput gain equals baseline time divided by updated SIMD time minus one. The per-round comparisons use the previous SIMD build as baseline. These runs were separate from the cross-runtime comparison above.

| Input | Previous SIMD | Updated scalar | Updated SIMD | Gain vs previous | Gain by round | Gain vs scalar |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| ASCII1MiB | 0.551 | 0.595 | 0.509 | +8.3% | +7.9%, +8.3%, +8.5% | +16.8% |
| EntityHeavy1MiB | 1.347 | 1.375 | 1.370 | -1.7% | -1.4%, -2.3%, -2.1% | +0.4% |
| KoreanUTF81MiB | 0.868 | 0.856 | 0.578 | +50.1% | +50.3%, +49.7%, +50.7% | +48.1% |
| Mixed1MiB | 2.263 | 2.185 | 2.206 | +2.6% | +2.6%, +3.9%, +1.0% | -0.9% |
| TagHeavy1MiB | 5.899 | 5.796 | 5.745 | +2.7% | +1.7%, +2.7%, +5.1% | +0.9% |
| runtime-comparison-16mib | 29.736 | 28.944 | 29.125 | +2.1% | +2.6%, +1.6%, +1.7% | -0.6% |

## Why these changes

CPU profiles of BenchmarkCorpus before the changes put 54% of parser time in readStartTag including its callees on the 16 MiB input. On KoreanUTF8, scanTextRun and its inlined plain3 check accounted for about 96% of samples. These profiles exclude the checksum consumer. We kept the attribute character table and dropped name-loop unrolling because its gains were inconsistent. Of the 16, 32 and 64 byte thresholds tested, 16 gave the fastest scan on 64 and 256 byte ASCII text. The scalar scanner retains its 64 byte threshold.

## Method

- Go 1.28rc1, Rust 1.100.1 with quick-xml 0.40.1 in release mode, Temurin 25.0.5.1 with Woodstox 6.7.0 and stax2-api 4.2.2, Node.js 26.15.0 with stax-xml 1.2.1.
- Ran `GOTOOLCHAIN=go1.28rc1 sh bench/crossrt.sh "$OUT" 10 3` with XML_BENCH_OUT set to a raw results directory, XML_BENCH_STAX pointing to the original runtime-comparison-16mib.xml and STAX_XML_DIST pointing to the built package entry. The script runs each engine sequentially. Go and Java warm up for at least three parses and one second. Rust and Node warm up for three parses. Each of ten samples averages repeated parses over at least 100 ms.
- For the paired runs, built ./bench/gobench before the changes, then after the changes with and without `-tags=xmlnosimd`. Ran `gobench xmltext FILE 3 10 memory` on every input. Rotated the order each round from updated scalar, previous SIMD, updated SIMD to previous SIMD, updated SIMD, updated scalar and then updated SIMD, updated scalar, previous SIMD.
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
