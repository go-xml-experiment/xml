# xml

An experimental XML module for Go. It provides an `encoding/xml`-shaped package for migration, a stricter semantic marshaling API, and a low-level streaming tokenizer.

| Import path | Use |
|---|---|
| `github.com/go-xml-experiment/xml/v1` | Migrate code written for `encoding/xml`; change the import path. |
| `github.com/go-xml-experiment/xml` | Use the v2 marshaling API for new code when its stricter semantics fit. |
| `github.com/go-xml-experiment/xml/xmltext` | Read and write XML tokens without reflection. |

The module requires Go 1.25 or later. It is experimental: it has no tagged v1.0 release, and its APIs may change. `/v1` aims to match `encoding/xml`'s API and behavior, but as a standalone module it requires an import-path change and defines distinct Go types. Its compatibility tests cover specific cases, not every possible input or extension.

On amd64 and arm64, Go 1.28 and later automatically use SIMD to scan XML text and escape output. Build with `-tags=xmlnosimd` to disable this optimization. Earlier Go versions, other architectures, and toolchains with SIMD disabled use the scalar implementation.

## Packages

### `/v1`: migration from `encoding/xml`

`/v1` provides familiar names such as `Marshal`, `Unmarshal`, `Decoder`, `Encoder`, `Name`, `Attr`, `Token`, `Marshaler`, and `Unmarshaler`. It is implemented on `xmltext` with compatibility behavior, and the repository tests compare tokens, errors, positions, and output with a frozen copy of the standard library implementation.

For standalone use, change the import:

```go
import xml "github.com/go-xml-experiment/xml/v1"
```

The API shapes are similar, but the types are distinct. For example, `/v1`.Name and `encoding/xml`.Name are different types, and a custom method accepting `*encoding/xml.Decoder` does not implement `/v1`.Unmarshaler, which requires `*v1.Decoder`. Dependencies that expose standard-library XML types may need coordinated migration. Passing token values between the packages also requires conversion.

Use `/v1` when migrating existing code that depends on the `encoding/xml` API. For new code, prefer the root v2 API when its stricter namespace matching and validation are appropriate. Compatibility tests cover specific cases; they do not establish complete equivalence for every input or extension.

### Root package: semantic marshal and unmarshal

The root package provides `Marshal`, `MarshalWrite`, `MarshalEncode`, `Unmarshal`, `UnmarshalRead`, and `UnmarshalDecode`. `Options` can add custom marshalers and unmarshalers or change unknown-name and zero-field handling. Custom value handlers use `MarshalerTo` and `UnmarshalerFrom`, which work with `xmltext.Encoder` and `xmltext.Decoder`.

In the checked-in Apple M4 benchmark on the 16 MiB catalog, root v2 struct unmarshal took 43.26 ms versus 80.66 ms for `/v1`; marshal took 28.11 ms versus 40.18 ms. These results favor the direct v2 API for that workload, but do not predict every application. See the [benchmark details](bench/standalone/README.md).

By default, names match with their namespace included. A tag without a namespace refers to a name in no namespace; it does not match that local name in another namespace. `XMLName` tags can use `qualified` to put otherwise unqualified element names in the element's namespace. Unmarshal can retain namespace declarations in a `,any,attr` attribute slice so marshaling can preserve prefixes. Without retained declarations, marshaling may choose generated prefixes. These rules differ from `encoding/xml`, which matches an unqualified name in any namespace.

### `/xmltext`: token streaming

`xmltext.Decoder` returns tokens backed by decoder-owned memory. A token and its text or attribute views are valid only until the next decoder call; use `Token.Clone` to keep one. `AttrIter` walks attributes without allocating. `SplitText` supports bounded text pieces for large text nodes. This package does not use reflection to map tokens to Go structs.

```go
package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/go-xml-experiment/xml/xmltext"
)

func main() {
	d := xmltext.NewDecoder(strings.NewReader(`<greeting>안녕하세요</greeting>`))
	for {
		tok, err := d.ReadToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			panic(err)
		}
		if tok.Kind() == xmltext.Text {
			fmt.Println(string(tok.Text()))
		}
	}
}
```

## Example

```go
package main

import (
	"fmt"

	xml "github.com/go-xml-experiment/xml"
)

type Message struct {
	XMLName struct{} `xml:"message"`
	Text    string   `xml:",chardata"`
}

func main() {
	var message Message
	if err := xml.Unmarshal([]byte(`<message>hello</message>`), &message); err != nil {
		panic(err)
	}
	fmt.Println(message.Text)
}
```

## Compatibility and XML behavior

The root package and default `xmltext` profile validate XML structure and namespace use more strictly than `encoding/xml`. They reject inputs such as undeclared prefixes, duplicate expanded attribute names, and malformed XML declarations. Use `/v1` when existing code relies on `encoding/xml`-style leniency, and check the compatibility tests for the specific behavior you need.

The default profile recognizes the five predefined XML entities. Applications can supply additional named entities with `xmltext.WithEntities`; entity declarations in an internal DTD subset are not processed. UTF-8 is the default input encoding. Other declared encodings can be converted with an application-supplied `WithCharsetReader`; UTF-16 input is not supported. The parser does not implement XML validation against a DTD.

XML names and namespace rules follow XML 1.0 and Namespaces in XML as implemented by this module. Marshal output preserves document meaning, not necessarily input bytes, prefixes, attribute order, or empty-element spelling. Namespace prefixes can change unless declarations are retained.

## Performance

The benchmark suite added for this standalone module reports results from this repository, not from the earlier modified Go source tree. On the tested Apple M4 / macOS arm64 environment, `/v1` and the root package were faster than the standard library on the 16 MiB struct workload. Tokenizer results vary by workload; `/v1` took 15% less time on the tag-heavy 1 MiB fixture. The full sample set, `benchstat` output, and reproduction steps are in [`bench/standalone`](bench/standalone/README.md).

These measurements cover one machine and one Go toolchain. They are not a cross-platform claim. The benchmark directory documents the 16 MiB fixture and all smaller workloads.

The [SIMD and scalar comparison](bench/simd-go1.28rc1-darwin-arm64.md) includes byte-slice reading, buffered reading and writing. Earlier Go 1.28rc1 measurements cover the [initial SIMD reader](bench/reader-go1.28rc1-darwin-arm64.md), [text and attribute scanning](bench/reader-go1.28rc1-darwin-arm64-optimized.md), and [numeric character references and writers](bench/entity-writer-go1.28rc1-darwin-arm64.md). The reports describe successive development builds. Each links to its raw samples.

## Development

Run the test suite with:

```sh
go test ./...
```

Run the standalone benchmarks with:

```sh
bench/standalone/run.sh
```

To compare SIMD with the scalar implementation on amd64 or arm64, run the [portable benchmark suite](bench/wsl/README.md). It checks both builds against the same six documents, including a generated 16 MiB catalog.

```sh
sh bench/wsl/run.sh 1
```

## Project status

This is an experimental third-party module with no stable compatibility guarantee yet. The associated standard-library proposal, [golang/go#82926](https://github.com/golang/go/issues/82926), is closed; that proposal does not represent Go team endorsement of this module.

The implementation originated in the [Clickin/go-xml-v2 Go tree experiment](https://github.com/Clickin/go-xml-v2/tree/xml-v2-poc) and was adapted as a standalone module. See [LICENSE](LICENSE) for licensing terms.
