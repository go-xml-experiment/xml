# Standalone module benchmarks

These measurements use the standalone module in this repository and the standard library from the same Go toolchain. They do not reuse the historical `GOEXPERIMENT=xmlv2` results.

## Reproduce

From the repository root, run:

```sh
bench/standalone/run.sh
```

The script honors `GOTOOLCHAIN` (default `local`) and records the Go version in the result file. It runs `TestStandaloneEquivalence`, then runs `go test ./bench/standalone -run '^$' -bench 'Benchmark(Token|Unmarshal|Marshal)$' -benchmem -benchtime=150ms -count=10`. Setup, file reads, and fixture generation happen before each benchmark timer starts. Correctness comparisons run before the timer starts or after it stops; the unmarshal benchmarks compare the last decoded value with the expected value after the timed loop. Inputs are held in memory during timing; results are warm-cache measurements, not file I/O measurements. The command writes raw Go benchmark output to the path given as its first argument, or `bench/standalone/results.txt` by default.

Use `benchstat` to compare the implementation columns in a raw result file:

```sh
bench/standalone/compare.sh bench/standalone/results.txt
```

`compare.sh` requires `benchstat` on `PATH`. The recorded summary uses `golang.org/x/perf/cmd/benchstat` version `v0.0.0-20261009192801-be2c69fb417e`. Raw output and that summary are checked in alongside this document.

## Measured environment

- Go `go1.27.2`, `darwin/arm64`
- macOS `26.5.2`
- Apple M4, 10 CPU cores, 16 GiB memory
- `GOMAXPROCS` unset; `GOEXPERIMENT` unset
- Source revision at measurement: `5b6beafd8ca94efda9d0e4961792d42877fc7c71`; the standalone benchmark harness was untracked at that revision and is now in this directory

Only this OS and architecture were available for this run. Do not treat it as a Windows or Linux result.

## Workloads and fixtures

The checked-in inputs are read once outside timed sections. Five 1 MiB fixtures and one small semantic fixture were added to `bench/corpus` by repository commit `b6555d8` when the Go tree implementation was imported. Their current byte lengths and SHA-256 values are:

| File | Bytes | SHA-256 |
|---|---:|---|
| `ASCII1MiB.xml` | 1,048,576 | `c321a8828bcdf01ea3a1c6e1df9d501fbe9954ea18bbb91b4a4a5607afa1c794` |
| `EntityHeavy1MiB.xml` | 1,048,576 | `b49f9c8e80099ff5a17d03871fcb6baf80ccf1455f4622e29935a3c8d5acdade` |
| `KoreanUTF81MiB.xml` | 1,048,576 | `4a4bf703abf2b140622072eec07793c1f80ada92a408cc214e188c59de69147c` |
| `Mixed1MiB.xml` | 1,048,576 | `b1bb5a969456688f5902f0d7065a333407cabce00999d36c876a66f5ae709de5` |
| `TagHeavy1MiB.xml` | 1,048,576 | `123464244e1b3d81a6d1444e485128fd39f4c33f21536b32792d7ae65c415f29` |
| `semantic.xml` | 114 | `3cec54a107d7c16a43f54aa6f13b9cb16405ff46a48b41285354a58771ba7a6d` |

The harness generates deterministic attribute-heavy and namespace-heavy XML in memory. Their byte lengths and SHA-256 values are 756,007 / `4caeac69c200b0d9e946db7fea0a4f40394c3557883724a3df5b461c569e1c05` and 784,049 / `b8d14582ce005b94032867ed28e4410bf720f7ca7208e7e036ec8e657439a526`, respectively.

The 16 MiB catalog is also generated in memory. Its generator ports `gen16mib.py` from the sibling `go-xml-v2-bench` repository, which describes the source as the `Clickin/stax-xml` `runtime-matrix.mjs` fixture at `07cca8a0`. The exact output is 16,777,038 bytes with SHA-256 `1285dbb0d198c4c5e579faa626f7ef02b0b279b1182d37d4039f3acb5929d7d4`. The harness checks both values.

## What is compared

| Operation | Implementations | Equivalence check |
|---|---|---|
| Token streaming | `encoding/xml`, `/v1`, `/xmltext` | Compare event counts and an FNV-64a checksum over event kinds, expanded element names, ordinary attribute names and values, and text. Namespace declaration attributes are excluded because APIs represent them differently. |
| Struct unmarshal | `encoding/xml`, `/v1`, root package | Decode `Mixed1MiB.xml` and the 16 MiB catalog into shared Go record types and compare every field. |
| Struct marshal | `encoding/xml`, `/v1`, root package | Marshal both record sets, then decode each output with `encoding/xml` and compare every field. Output bytes may differ. |

There is no root-package tokenizer API, and `xmltext` has no reflection-based struct marshal/unmarshal API; those cells are not applicable. The streaming checksum is a useful regression check for these events, not proof of complete XML semantic equivalence. Workloads are valid UTF-8 XML; the namespace benchmark exercises namespace resolution, not every namespace edge case.

The streaming timer includes tokenization and the same checksum consumer for each implementation. It does not compare a tokenizer with a struct decoder. `ns/op`, `B/op`, and `allocs/op` are emitted by `go test -benchmem`; large-input throughput is reported in the raw output.

## Summary

The table reports medians from 10 samples on the environment above. "Relative" is standard-library time divided by standalone time. The primary struct comparison uses the 16 MiB catalog; the existing `Mixed1MiB.xml` comparison remains in the raw results.

| Operation | Standard library | Standalone | Relative speed | Allocations / bytes per op (standard → standalone) |
|---|---:|---:|---:|---|
| Token stream | 174.11 ms | `/v1`: 73.02 ms | 2.38× | 3.126M → 1.361M allocs; 101.65 → 53.04 MiB |
| Token stream | 174.11 ms | `/xmltext`: 36.98 ms | 4.71× | 3.126M → 152 allocs; 101.65 MiB → 38.73 KiB |
| Struct unmarshal | 223.69 ms | `/v1`: 80.66 ms | 2.77× | 4.600M → 1.025M allocs; 182.17 → 56.06 MiB |
| Struct unmarshal | 223.69 ms | root: 43.26 ms | 5.17× | 4.600M → 563.6k allocs; 182.17 → 48.24 MiB |
| Struct marshal | 65.45 ms | `/v1`: 40.18 ms | 1.63× | 512,475 → 26 allocs; 64.14 → 40.00 MiB |
| Struct marshal | 65.45 ms | root: 28.11 ms | 2.33× | 512,475 → 22 allocs; 64.14 → 55.84 MiB |

For the 16 MiB input, token throughput was 91.90 MiB/s for the standard library, 219.13 MiB/s for `/v1`, and 432.67 MiB/s for `/xmltext`. Struct unmarshal throughput was 71.53, 198.37, and 369.85 MiB/s, respectively. Marshal throughput, measured against each implementation's output size, was 242.0, 394.2, and 563.4 MiB/s.

On the 16 MiB struct workload, root v2 was 1.86× faster than `/v1` at unmarshal and 1.43× faster at marshal. Root marshal allocated more bytes than `/v1` on that record set. Results vary by workload: `/v1` token streaming was 15% faster on `TagHeavy1MiB.xml`, and used more allocation bytes on the ASCII, Korean, entity-heavy, and small fixtures. The full per-workload results are in [`results-darwin-arm64-go1.27.2.txt`](results-darwin-arm64-go1.27.2.txt) and [`benchstat-summary.txt`](benchstat-summary.txt).
