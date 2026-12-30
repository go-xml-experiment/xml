# Replacing invalid XML characters

The v2 default rejects malformed UTF-8 and characters outside the
[XML 1.0 Char production](https://www.w3.org/TR/xml/#charsets).
[Character references](https://www.w3.org/TR/xml/#sec-references) must satisfy
the same rule. In particular, escaping U+0001 numerically is illegal.
[XML 1.1](https://www.w3.org/TR/xml11/#charsets) has different rules for
restricted characters and is outside this change.

Use `xmltext.ReplaceInvalidCharacters(true)` to match the substitution used
by Go's encoding/xml and v1 for ordinary text and attributes. It also applies
to v2 CDATA. Like jsontext.AllowInvalidUTF8, this option belongs to the
syntactic layer. Its name describes the output action because the input can
be well-formed UTF-8 and the decoder is unaffected. A single switch covers
both cases. The shared escaper already handles them individually, advancing
one byte per UTF-8 decoding error and one rune per forbidden scalar.
No sanitizing copy, second validation pass or change to the scanning kernels
is required. Namespace URIs have a strict escape mode so distinct bindings
cannot collapse. CDATA uses the same scanner without markup escaping after
the existing section splitting.

## Measurements

Apple M4, darwin/arm64, Go 1.27.5. Baseline production code at 5b6beaf.
The historical run used builds with and without `GOEXPERIMENT=simd`. For current comparisons, run the command below on Go 1.28+ and repeat with `-tags=xmlnosimd`.

```sh
go test -run '^$' -bench '^BenchmarkCharacters' -benchtime=60ms -count=6 .
```

Each cell shows the median **ns/op · B/op · allocs/op · MB/s**.
Throughput counts input payload bytes. Fractional allocations can occur
when taking the median of six rounded measurements. The 1 KiB, 64 KiB
and 1 MiB cases use ASCII attributes. The batch contains 1,000 entries.
Stream reuses an encoder writing escaped text to io.Discard. Other
cases marshal into memory. The last three rows use 1 KiB attributes with
one trailing control, all controls, or all malformed bytes. Strict v2
returns an error in those rows, so throughput is omitted and error timings
should only be compared with each other.

### Portable Go

| Input | encoding/xml | v1 | v2 before | v2 strict | v2 replace |
|---|---:|---:|---:|---:|---:|
| short | 1,107 · 4,592 · 9 · 9.9 | 333 · 48 · 1 · 33.0 | 321 · 64 · 2 · 34.3 | 253 · 64 · 2 · 43.6 | 250 · 64 · 2 · 44.0 |
| long | 1,098 · 4,816 · 9 · 232.1 | 379 · 288 · 1 · 673.2 | 344 · 320 · 2 · 740.4 | 360 · 320 · 2 · 708.0 | 352 · 320 · 2 · 724.4 |
| unicode | 2,030 · 5,424 · 9 · 410.0 | 1,124 · 896 · 1 · 740.4 | 1,626 · 928 · 2 · 512.4 | 1,103 · 928 · 2 · 754.3 | 1,084 · 928 · 2 · 767.7 |
| escaped | 1,006 · 4,592 · 9 · 6.0 | 303 · 64 · 1 · 19.8 | 339 · 80 · 2 · 17.7 | 280 · 80 · 2 · 21.5 | 265 · 80 · 2 · 22.7 |
| text | 6,845 · 8,624 · 10 · 146.1 | 5,281 · 3,074 · 1 · 189.4 | 6,240 · 3,106 · 2 · 160.2 | 5,204 · 3,106 · 2 · 192.2 | 5,204 · 3,106 · 2 · 192.2 |
| 1K | 2,356 · 5,680 · 9 · 434.7 | 604 · 1,152 · 1 · 1,695.0 | 610 · 1,184 · 2 · 1,677.9 | 582 · 1,184 · 2 · 1,770.7 | 702 · 1,184 · 2 · 1,458.2 |
| 64K | 118,238 · 82,352 · 10 · 554.5 | 30,406 · 147,625 · 5 · 2,156.3 | 46,944 · 221,460 · 7 · 1,399.8 | 35,016 · 221,446 · 7 · 1,873.9 | 33,442 · 221,438 · 7 · 1,961.6 |
| 1M | 1,735,078 · 1,065,393 · 10 · 604.3 | 443,258 · 3,163,254 · 7 · 2,365.7 | 603,383 · 4,220,340 · 10 · 1,739.7 | 393,268 · 4,220,348 · 10 · 2,667.1 | 369,762 · 4,220,296 · 9.5 · 2,840.2 |
| batch | 209,440 · 243,488 · 2013 · 52.5 | 142,876 · 41,078 · 1 · 77.0 | 85,202 · 27,406 · 2 · 129.1 | 72,004 · 27,396 · 2 · 152.8 | 71,418 · 27,396 · 2 · 154.0 |
| stream | 5,284 · 1,136 · 3 · 193.9 | 4,465 · 0 · 0 · 229.3 | 6,125 · 417 · 2 · 167.2 | 4,534 · 416 · 2 · 225.9 | 4,483 · 416 · 2 · 228.4 |
| sparse | 2,423 · 5,680 · 9 · 422.7 | 586 · 1,152 · 1 · 1,748.6 | 491 · 48 · 2 · error | 386 · 48 · 2 · error | 585 · 1,184 · 2 · 1,750.4 |
| dense | 9,504 · 7,728 · 9 · 107.8 | 5,384 · 3,203 · 1 · 190.3 | 241 · 48 · 2 · error | 232 · 48 · 2 · error | 5,082 · 3,235 · 2 · 201.5 |
| malformed | 10,351 · 7,728 · 9 · 98.9 | 5,190 · 3,203 · 1 · 197.3 | 257 · 48 · 2 · error | 234 · 48 · 2 · error | 5,138 · 3,235 · 2 · 199.3 |

### arm64 SIMD

| Input | encoding/xml | v1 | v2 before | v2 strict | v2 replace |
|---|---:|---:|---:|---:|---:|
| short | 763 · 4,592 · 9 · 14.4 | 289 · 48 · 1 · 38.0 | 272 · 64 · 2 · 40.4 | 252 · 64 · 2 · 43.7 | 253 · 64 · 2 · 43.5 |
| long | 1,029 · 4,816 · 9 · 247.8 | 344 · 288 · 1 · 740.6 | 374 · 320 · 2 · 683.3 | 341 · 320 · 2 · 747.3 | 318 · 320 · 2 · 801.6 |
| unicode | 2,088 · 5,424 · 9 · 398.6 | 1,274 · 896 · 1 · 653.5 | 1,498 · 928 · 2 · 555.9 | 1,254 · 928 · 2 · 663.9 | 1,120 · 928 · 2 · 742.6 |
| escaped | 890 · 4,592 · 9 · 6.7 | 301 · 64 · 1 · 19.9 | 336 · 80 · 2 · 17.9 | 263 · 80 · 2 · 22.8 | 262 · 80 · 2 · 22.9 |
| text | 6,643 · 8,624 · 10 · 150.5 | 3,406 · 3,074 · 1 · 293.6 | 3,761 · 3,106 · 2 · 265.9 | 3,598 · 3,106 · 2 · 278.0 | 3,553 · 3,106 · 2 · 281.5 |
| 1K | 2,340 · 5,680 · 9 · 437.6 | 486 · 1,152 · 1 · 2,108.1 | 480 · 1,184 · 2 · 2,133.3 | 433 · 1,184 · 2 · 2,364.4 | 453 · 1,184 · 2 · 2,263.4 |
| 64K | 109,161 · 82,352 · 10 · 600.4 | 16,416 · 147,616 · 5 · 3,994.8 | 32,460 · 221,435 · 7 · 2,024.6 | 24,480 · 221,416 · 7 · 2,677.8 | 22,504 · 221,417 · 7 · 2,917.0 |
| 1M | 1,897,638 · 1,065,393 · 10 · 554.7 | 274,255 · 3,163,360 · 7 · 3,823.4 | 360,901 · 4,220,333 · 9.5 · 2,908.4 | 413,718 · 4,220,356 · 10 · 2,536.0 | 544,076 · 4,220,308 · 10 · 1,974.6 |
| batch | 295,012 · 243,490 · 2013 · 38.2 | 159,050 · 41,082 · 1 · 69.2 | 72,306 · 27,402 · 2 · 152.1 | 70,823 · 27,353 · 2 · 155.3 | 74,865 · 27,351 · 2 · 147.0 |
| stream | 5,798 · 1,136 · 3 · 176.9 | 3,504 · 0 · 0 · 292.3 | 3,614 · 416 · 2 · 283.3 | 3,618 · 416 · 2 · 283.0 | 3,708 · 416 · 2 · 276.6 |
| sparse | 2,749 · 5,680 · 9 · 372.5 | 592 · 1,152 · 1 · 1,731.3 | 313 · 48 · 2 · error | 354 · 48 · 2 · error | 585 · 1,184 · 2 · 1,750.6 |
| dense | 16,010 · 7,728 · 9 · 64.6 | 8,040 · 3,203 · 1 · 127.6 | 235 · 48 · 2 · error | 300 · 48 · 2 · error | 10,324 · 3,236 · 2 · 99.6 |
| malformed | 24,636 · 7,728 · 9 · 41.6 | 8,396 · 3,203 · 1 · 122.3 | 237 · 48 · 2 · error | 498 · 48 · 2 · error | 6,564 · 3,235 · 2 · 156.0 |

## Timing variability and follow-up

The six-sample runs were noisy. For example, replacement on portable 1 KiB
inputs appeared 21% slower than strict mode (p = 0.015), and SIMD 1 MiB
timings varied substantially. To check these results, I alternated baseline
and modified test binaries for ten rounds at 150 ms per case after the
race tests finished. These are median ns/op. The two p columns compare
before with strict and strict with replacement, respectively. With benchstat
unavailable, I used two-sided exact permutation tests of rank sums with
average ranks for ties. The p values are unadjusted.

| Input | Before | Strict | Replace | p before/strict | p strict/replace |
|---|---:|---:|---:|---:|---:|
| Portable long | 314.9 | 315.8 | 316.5 | .579 | .739 |
| Portable 1 KiB | 518.3 | 520.1 | 520.0 | .529 | .436 |
| SIMD 1 MiB | 241,743 | 250,391 | 252,440 | .579 | .853 |
| SIMD batch | 68,897 | 69,157 | 69,070 | .739 | .631 |

No valid-input strict slowdown reached p < .05 in either series. The
follow-up did not reproduce the 1 KiB penalty. SIMD 1 MiB strict was still
3.6% slower at the median, so small regressions cannot be ruled out.
Allocation counts were stable except for variability on the 1 MiB case
(9–10 allocations with similar byte counts). There is no evidence of an
extra per-value allocation. The substitution itself expands a forbidden
ASCII byte or malformed byte to three output bytes. Dense cases therefore
require more output space than equally long ASCII input.
