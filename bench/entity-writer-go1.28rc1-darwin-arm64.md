# Character references and writer benchmarks

Apple M4, darwin/arm64, Go 1.28rc1. The processor was not locked to a fixed frequency.

## EntityHeavy reader

The same byte-slice consumer parsed the 1 MiB document before and after the character reference change. Both binaries used the default SIMD build. Each run used three warm-ups with a one-second minimum and ten timed samples. All 60 samples matched the expected three events and checksum 211498409. The comparison isolates the combined changes to numeric parsing and single-byte appends. It does not establish why the previous build lost 1.7%.

| Round | Order | Before (ms) | After (ms) | Throughput gain |
| --- | --- | ---: | ---: | ---: |
| 1 | before, after | 1.3186 | 1.0780 | +22.3% |
| 2 | after, before | 1.3532 | 1.0997 | +23.0% |
| 3 | before, after | 1.3219 | 1.0912 | +21.1% |
| Median | | 1.3219 | 1.0912 | +21.1% |

## Cross-runtime writer

[Individual writer samples](entity-writer-go1.28rc1-darwin-arm64.csv) include each engine’s original event count. Engines may split consecutive text into different numbers of events. Verification combines consecutive text before comparing checksums.

The crosswriter.sh run used the same six inputs, Rust quick-xml 0.40.1, Java 25.0.5.1 with Woodstox 6.7.0 and Go 1.28rc1. The benchmark writes preloaded events to memory, excluding input parsing and output verification. Each cell is median time per document and throughput in input MiB/s over ten samples after warm-up. All seven outputs per document passed strict decoding and matched the input event count and checksum. Frozen XML uses the repository's internal/legacyxml copy. Legacy output uses the xmltext encoder's compatibility settings.

| input | quick-xml | xmltext scalar | xmltext SIMD | Legacy output (scalar) | Woodstox | Frozen XML |
|---|---:|---:|---:|---:|---:|---:|
| ASCII1MiB | 0.357 ms / 2,800 | 0.165 ms / 6,068 | 0.108 ms / 9,272 | 0.167 ms / 5,971 | 0.916 ms / 1,092 | 1.471 ms / 680 |
| EntityHeavy1MiB | 0.449 ms / 2,225 | 0.739 ms / 1,354 | 0.632 ms / 1,582 | 1.078 ms / 927 | 0.544 ms / 1,838 | 1.255 ms / 797 |
| KoreanUTF81MiB | 0.503 ms / 1,987 | 0.917 ms / 1,091 | 0.839 ms / 1,192 | 0.914 ms / 1,094 | 0.701 ms / 1,427 | 1.047 ms / 955 |
| Mixed1MiB | 2.251 ms / 444 | 1.320 ms / 757 | 1.222 ms / 818 | 1.478 ms / 677 | 1.454 ms / 688 | 2.471 ms / 405 |
| TagHeavy1MiB | 1.585 ms / 631 | 2.501 ms / 400 | 2.482 ms / 403 | 4.139 ms / 242 | 3.041 ms / 329 | 7.465 ms / 134 |
| runtime-comparison-16mib | 21.658 ms / 739 | 16.542 ms / 967 | 16.679 ms / 959 | 17.700 ms / 904 | 18.165 ms / 881 | 37.110 ms / 431 |

The SIMD writer benefited most on long ASCII text. For the 16 MiB book document the two Go builds differed by less than 1%. These writer figures are from one process per variant and input. The [portable suite](wsl/README.md) alternates the order over three rounds by default.
