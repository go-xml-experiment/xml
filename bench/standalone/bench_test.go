package standalone

import (
	"bytes"
	"crypto/sha256"
	std "encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	xml "github.com/go-xml-experiment/xml"
	xmlv1 "github.com/go-xml-experiment/xml/v1"
	"github.com/go-xml-experiment/xml/xmltext"
)

type article struct {
	ID        string `xml:"id,attr"`
	Lang      string `xml:"lang,attr"`
	Title     string `xml:"title"`
	Paragraph string `xml:"p"`
}
type document struct {
	Articles []article `xml:"article"`
}

type chapter struct {
	Number string `xml:"number,attr"`
	Text   string `xml:",chardata"`
}
type book struct {
	ID          string    `xml:"id,attr"`
	Lang        string    `xml:"lang,attr"`
	Code        string    `xml:"code,attr"`
	Title       string    `xml:"title"`
	Author      string    `xml:"author"`
	Description string    `xml:"description"`
	Chapters    []chapter `xml:"chapter"`
}
type catalog struct {
	Books []book `xml:"book"`
}

type streamHasher struct {
	events int
	sum    uint64
}

func (h *streamHasher) string(s string) {
	for i := 0; i < len(s); i++ {
		h.sum ^= uint64(s[i])
		h.sum *= 1099511628211
	}
	h.sum *= 1099511628211
}

func (h *streamHasher) bytes(p []byte) {
	for _, b := range p {
		h.sum ^= uint64(b)
		h.sum *= 1099511628211
	}
	h.sum *= 1099511628211
}

func (h *streamHasher) token(kind, space, local string) {
	h.events++
	h.string(kind)
	h.string(space)
	h.string(local)
}

func (h *streamHasher) attr(space, local, value string) {
	h.string(space)
	h.string(local)
	h.string(value)
}

func (h *streamHasher) attrBytes(space, local string, value []byte) {
	h.string(space)
	h.string(local)
	h.bytes(value)
}

func corpus() map[string][]byte {
	out := map[string][]byte{}
	files, err := filepath.Glob("../corpus/*1MiB.xml")
	if err != nil {
		panic(err)
	}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			panic(err)
		}
		out[filepath.Base(file)] = b
	}
	b, err := os.ReadFile("../corpus/semantic.xml")
	if err != nil {
		panic(err)
	}
	out["small.xml"] = b
	out["attributes-generated.xml"] = []byte("<r>" + strings.Repeat(`<item id="7" kind="book" lang="ko" price="12.5" code="한글"/>`, 12000) + "</r>")
	out["namespaces-generated.xml"] = []byte(`<r xmlns:p="urn:products" xmlns:q="urn:meta">` + strings.Repeat(`<p:item q:id="7"><p:name>한글</p:name></p:item>`, 16000) + `</r>`)
	out["Runtime16MiB.xml"] = runtimeFixture()
	return out
}

func runtimeFixture() []byte {
	const target = 16 << 20
	const header = `<?xml version="1.0" encoding="UTF-8"?>` + "\n<root>\n"
	const footer = `</root>` + "\n"
	var b strings.Builder
	b.Grow(target)
	b.WriteString(header)
	for i := 0; b.Len()+len(footer) < target; i++ {
		el := fmt.Sprintf("  <book id=\"book-%d\" lang=\"en\" code=\"%d\"><title>Runtime Benchmark %d</title><author>Author %d</author><description>Full string checksum text payload %d with stable words and numbers.</description><chapter number=\"1\">Intro %d</chapter><chapter number=\"2\">Body %d</chapter></book>\n", i, i%97, i, i%4096, i, i, i)
		if b.Len()+len(el)+len(footer) > target {
			break
		}
		b.WriteString(el)
	}
	b.WriteString(footer)
	data := []byte(b.String())
	if len(data) != 16_777_038 || fmt.Sprintf("%x", sha256.Sum256(data)) != "1285dbb0d198c4c5e579faa626f7ef02b0b279b1182d37d4039f3acb5929d7d4" {
		panic("16 MiB benchmark fixture differs from the reference corpus")
	}
	return data
}

// streamCheck compares expanded names, ordinary attributes and text.
func streamCheck(engine string, b []byte) (streamHasher, error) {
	var h streamHasher
	h.sum = 14695981039346656037
	start := func(space, local string) { h.token("S", space, local) }
	attr := func(space, local, value string) { h.attr(space, local, value) }
	attrBytes := func(space, local string, value []byte) { h.attrBytes(space, local, value) }
	end := func(space, local string) { h.token("E", space, local) }
	text := func(p []byte) { h.token("T", "", ""); h.bytes(p) }
	switch engine {
	case "stdlib":
		d := std.NewDecoder(bytes.NewReader(b))
		for {
			t, e := d.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				return streamHasher{}, e
			}
			switch v := t.(type) {
			case std.StartElement:
				start(v.Name.Space, v.Name.Local)
				for _, a := range v.Attr {
					if a.Name.Space != "xmlns" && (a.Name.Space != "" || a.Name.Local != "xmlns") {
						attr(a.Name.Space, a.Name.Local, a.Value)
					}
				}
			case std.EndElement:
				end(v.Name.Space, v.Name.Local)
			case std.CharData:
				text(v)
			}
		}
	case "v1":
		d := xmlv1.NewDecoder(bytes.NewReader(b))
		for {
			t, e := d.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				return streamHasher{}, e
			}
			switch v := t.(type) {
			case xmlv1.StartElement:
				start(v.Name.Space, v.Name.Local)
				for _, a := range v.Attr {
					if a.Name.Space != "xmlns" && (a.Name.Space != "" || a.Name.Local != "xmlns") {
						attr(a.Name.Space, a.Name.Local, a.Value)
					}
				}
			case xmlv1.EndElement:
				end(v.Name.Space, v.Name.Local)
			case xmlv1.CharData:
				text(v)
			}
		}
	case "xmltext":
		d := xmltext.NewDecoder(bytes.NewReader(b))
		for {
			t, e := d.ReadToken()
			if e == io.EOF {
				break
			}
			if e != nil {
				return streamHasher{}, e
			}
			switch t.Kind() {
			case xmltext.StartElement:
				it := t.Attrs()
				n := t.Name()
				start(n.Space, n.Local)
				for it.Next() {
					a := it.Name()
					value := it.Value()
					if a.Space != xmltext.XMLNSNamespace {
						attrBytes(a.Space, a.Local, value)
					}
				}
			case xmltext.EndElement:
				n := t.Name()
				end(n.Space, n.Local)
			case xmltext.Text, xmltext.CData:
				text(t.Text())
			}
		}
	default:
		return streamHasher{}, fmt.Errorf("unknown engine %s", engine)
	}
	return h, nil
}

func decode[T any](engine string, b []byte) (T, error) {
	var v T
	var err error
	switch engine {
	case "stdlib":
		err = std.Unmarshal(b, &v)
	case "v1":
		err = xmlv1.Unmarshal(b, &v)
	case "root":
		err = xml.Unmarshal(b, &v)
	default:
		err = fmt.Errorf("unknown engine %s", engine)
	}
	return v, err
}

func marshal(engine string, v any) ([]byte, error) {
	switch engine {
	case "stdlib":
		return std.Marshal(v)
	case "v1":
		return xmlv1.Marshal(v)
	case "root":
		return xml.Marshal(v)
	}
	return nil, fmt.Errorf("unknown engine %s", engine)
}

func checkRecords[T any](t *testing.T, data []byte) {
	t.Helper()
	want, err := decode[T]("stdlib", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, engine := range []string{"stdlib", "v1", "root"} {
		if engine != "stdlib" {
			got, err := decode[T](engine, data)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("%s decoded %T differs: %v", engine, want, err)
			}
		}
		out, err := marshal(engine, want)
		if err != nil {
			t.Fatalf("%s marshal %T: %v", engine, want, err)
		}
		got, err := decode[T]("stdlib", out)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s marshaled %T differs: %v", engine, want, err)
		}
	}
}

func TestStandaloneEquivalence(t *testing.T) {
	files := corpus()
	checkRecords[document](t, files["Mixed1MiB.xml"])
	checkRecords[catalog](t, files["Runtime16MiB.xml"])
	for file, data := range files {
		want, err := streamCheck("stdlib", data)
		if err != nil {
			t.Fatalf("%s stdlib: %v", file, err)
		}
		for _, engine := range []string{"v1", "xmltext"} {
			got, err := streamCheck(engine, data)
			if err != nil || got != want {
				t.Fatalf("%s %s stream: %#v, %v, want %#v", engine, file, got, err, want)
			}
		}
	}
}

func BenchmarkToken(b *testing.B) {
	files := corpus()
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		data := files[name]
		for _, engine := range []string{"stdlib", "v1", "xmltext"} {
			b.Run(name+"/"+engine, func(b *testing.B) {
				expected, err := streamCheck(engine, data)
				if err != nil {
					b.Fatal(err)
				}
				b.SetBytes(int64(len(data)))
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					got, e := streamCheck(engine, data)
					if e != nil {
						b.Fatal(e)
					}
					if got != expected {
						b.Fatal("stream result changed")
					}
				}
			})
		}
	}
}

func BenchmarkUnmarshal(b *testing.B) {
	files := corpus()
	for _, engine := range []string{"stdlib", "v1", "root"} {
		b.Run("Mixed1MiB/"+engine, func(b *testing.B) { benchmarkUnmarshal[document](b, engine, files["Mixed1MiB.xml"]) })
		b.Run("Runtime16MiB/"+engine, func(b *testing.B) { benchmarkUnmarshal[catalog](b, engine, files["Runtime16MiB.xml"]) })
	}
}

func benchmarkUnmarshal[T any](b *testing.B, engine string, data []byte) {
	want, err := decode[T]("stdlib", data)
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	var got T
	for range b.N {
		got, err = decode[T](engine, data)
		if err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	if !reflect.DeepEqual(got, want) {
		b.Fatal("decoded records differ from encoding/xml")
	}
}

func BenchmarkMarshal(b *testing.B) {
	files := corpus()
	benchmarkMarshal[document](b, "Mixed1MiB", files["Mixed1MiB.xml"])
	benchmarkMarshal[catalog](b, "Runtime16MiB", files["Runtime16MiB.xml"])
}

func benchmarkMarshal[T any](b *testing.B, name string, data []byte) {
	records, err := decode[T]("stdlib", data)
	if err != nil {
		b.Fatal(err)
	}
	for _, engine := range []string{"stdlib", "v1", "root"} {
		b.Run(name+"/"+engine, func(b *testing.B) {
			out, err := marshal(engine, records)
			if err != nil {
				b.Fatal(err)
			}
			if got, err := decode[T]("stdlib", out); err != nil || !reflect.DeepEqual(records, got) {
				b.Fatalf("invalid marshal output: %v", err)
			}
			b.SetBytes(int64(len(out)))
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				got, err := marshal(engine, records)
				if err != nil {
					b.Fatal(err)
				}
				if len(got) != len(out) {
					b.Fatal("output length changed")
				}
			}
		})
	}
}
