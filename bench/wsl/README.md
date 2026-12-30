# SIMD validation on amd64 and arm64

Run from the repository root. In WSL, put the checkout on the Linux filesystem, for example under `~/src`.

```sh
sh bench/wsl/run.sh
```

Use Go 1.21+ with toolchain downloads enabled, Python 3.8+, tar, gzip and standard shell utilities including cmp. The default toolchain is Go 1.28rc1. Go may download it on the first run. To use an installed Go 1.28+ offline, run `GOTOOLCHAIN=local sh bench/wsl/run.sh`. No Java, Node, Rust or other checkout is needed.

- Check the platform and vector width in `environment.txt`. Linux also reports CPU flags when available.
- The default is three rounds. For a shorter check, run `sh bench/wsl/run.sh 1`. Close other CPU-intensive jobs and leave the power mode unchanged throughout a comparison.
- The script tests the default and `xmlnosimd` builds. It generates the 16 MiB stax-xml runtime comparison document locally and verifies the SHA-256 of all six inputs. The five 1 MiB cases cover ASCII, entities, Korean UTF-8, mixed text and tags. Each row of `expected.tsv` contains the input stem, event count, signed checksum and SHA-256.
- Each round alternates build order. Both readers (byte slice and buffered reader) must match the expected events and checksum. Both writers must emit identical bytes and the scalar decoder must reproduce the input events and checksum. Durations exclude file I/O and verification. Each process warms up for at least three iterations and one second, then records ten samples of at least 100 ms each.
- The printed results directory under `bench/out/` contains `summary.md`, test logs and raw JSON. The final `results.tar.gz` packages these with environment and input details. It excludes the binaries and generated XML. Review CPU and OS details before sharing.
- The table shows median time per document across process medians. Positive throughput gain means the default build was faster. The comparison uses the same source for both builds, so shared parser changes are present in both.

## Compare vector widths

Without a width option, the suite uses Go's selection and respects any
existing `GODEBUG` setting. One run at the selected width is sufficient for
the default suite. To compare widths on the same machine, run only the
commands it supports.

```sh
sh bench/wsl/run.sh --simd=128 3
sh bench/wsl/run.sh --simd=256 3
sh bench/wsl/run.sh --simd=512 3
```

For example, the [Intel Core i5-13600K baseline](amd64-8896217.md) used
256-bit vectors. On that machine, compare 128 and 256 bits. The 512-bit
run is optional.

The option sets the Go vector width limit through `GODEBUG=simd=N` for the
duration of the script. Before timing, the suite checks `simd.VectorBits()`
and `simd.Emulated()`. It stops if Go uses software emulation or selects a
different width from the one requested. The width describes the vectors
Go uses and does not identify a particular CPU instruction set.

Each run creates a separate `results.tar.gz`. Its `environment.txt` records
the requested and selected widths. Each throughput gain is relative to the
scalar build in that run. Compare SIMD times across runs to compare widths.

## Optional comparisons with other runtimes

The following scripts use a JDK with record support, Woodstox 6.7.0 and stax2-api 4.2.2 in the local Maven repository, and Rust with the locked crates cached. Set `XML_BENCH_CP` to an absolute Java classpath to supply the two jars directly. Set `STAX_XML_DIST` to the absolute path of the built stax-xml entry point to include Node.js.

```sh
cargo fetch --locked --manifest-path bench/rust/Cargo.toml
export GOTOOLCHAIN=go1.28rc1
sh bench/crossrt.sh bench/out/readers
sh bench/crosswriter.sh bench/out/writers
sh bench/staxwriter.sh bench/out/stax
```

The first two scripts use the five 1 MiB fixtures. To include the large catalog, set `XML_BENCH_STAX` to the absolute path of `runtime-comparison-16mib.xml` in the portable suite's results directory. The last script generates its own book records. Frozen XML refers to `internal/legacyxml`. The [standalone suite](../standalone/README.md) measures the installed Go standard library.
