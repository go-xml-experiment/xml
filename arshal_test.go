// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xml

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/go-xml-experiment/xml/internal/race"
	"github.com/go-xml-experiment/xml/internal/testenv"
	"io"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-xml-experiment/xml/xmltext"
)

type Name = xmltext.Name

type scalars struct {
	XMLName Name    `xml:"s"`
	B       bool    `xml:"b"`
	I       int     `xml:"i"`
	I8      int8    `xml:"i8,attr"`
	U       uint16  `xml:"u"`
	F       float64 `xml:"f"`
	F32     float32 `xml:"f32,attr"`
	S       string  `xml:"s"`
	Bytes   []byte  `xml:"bytes"`
	Arr     [3]byte `xml:"arr"`
	P       *int    `xml:"p"`
	PA      *string `xml:"pa,attr"`
}

type nested struct {
	XMLName  Name      `xml:"urn:n root"`
	ID       string    `xml:"id,attr"`
	Lang     string    `xml:"http://www.w3.org/XML/1998/namespace lang,attr,omitempty"`
	Items    []item    `xml:"items>item"`
	Note     string    `xml:"items>note,omitempty"`
	Text     string    `xml:",chardata"`
	Comment  string    `xml:",comment"`
	When     time.Time `xml:"when"`
	Ptrs     []*item   `xml:"ptr"`
	Embedded           // fields promoted
}

type item struct {
	N   int    `xml:"n,attr"`
	Val string `xml:",chardata"`
}

type Embedded struct {
	E1 string `xml:"e1"`
	E2 int    `xml:"e2,attr"`
}

func ptr[T any](v T) *T { return &v }

func roundtrip[T any](t *testing.T, in T, want string, opts ...Options) {
	t.Helper()
	b, err := Marshal(in, opts...)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if want != "" && string(b) != want {
		t.Fatalf("Marshal:\n got %s\nwant %s", b, want)
	}
	var out T
	if err := Unmarshal(b, &out, opts...); err != nil {
		t.Fatalf("Unmarshal(%s): %v", b, err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("roundtrip of %s:\n got %+v\nwant %+v", b, out, in)
	}
}

func TestRoundtripScalars(t *testing.T) {
	in := scalars{
		XMLName: Name{Local: "s"},
		B:       true, I: -3, I8: 7, U: 9, F: 1.5, F32: 0.25, S: "a<b&c",
		Bytes: []byte("raw"), Arr: [3]byte{'x', 'y', 'z'}, P: ptr(4), PA: ptr("pa"),
	}
	roundtrip(t, in, `<s i8="7" f32="0.25" pa="pa"><b>true</b><i>-3</i><u>9</u><f>1.5</f><s>a&lt;b&amp;c</s><bytes>raw</bytes><arr>xyz</arr><p>4</p></s>`)
}

func TestRoundtripNested(t *testing.T) {
	in := nested{
		XMLName: Name{Space: "urn:n", Local: "root"},
		ID:      "x1",
		Items:   []item{{1, "one"}, {2, "two"}},
		Text:    "hello",
		Comment: " c ",
		When:    time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Ptrs:    []*item{{N: 3}},
		Embedded: Embedded{
			E1: "e", E2: 5,
		},
	}
	roundtrip(t, in, `<ns1:root xmlns:ns1="urn:n" id="x1" e2="5"><items><item n="1">one</item><item n="2">two</item></items>hello<!-- c --><when>2026-01-02T03:04:05Z</when><ptr n="3"/><e1>e</e1></ns1:root>`)
}

func TestTopLevel(t *testing.T) {
	for _, tt := range []struct {
		in   any
		want string
	}{
		{item{N: 1, Val: "v"}, `<item n="1">v</item>`},
		{&item{N: 1}, `<item n="1"/>`},
		{[]item{{N: 1}, {N: 2}}, `<item n="1"/><item n="2"/>`},
		{struct {
			XMLName struct{} `xml:"anon"`
			A       int      `xml:"a"`
		}{A: 1}, `<anon><a>1</a></anon>`},
		{dynName{XMLName: Name{Local: "dyn"}}, `<dyn/>`},
		{dynName{}, `<dynName/>`},
	} {
		b, err := Marshal(tt.in, xmltext.AllowFragments(true))
		if err != nil {
			t.Errorf("Marshal(%#v): %v", tt.in, err)
			continue
		}
		if string(b) != tt.want {
			t.Errorf("Marshal(%#v):\n got %s\nwant %s", tt.in, b, tt.want)
		}
	}
	if b, err := Marshal(42); err != nil || string(b) != "<int>42</int>" {
		t.Errorf("Marshal(42) = %s, %v", b, err)
	}
	if b, err := Marshal([]int{1}); err != nil || string(b) != "<int>1</int>" {
		t.Errorf("Marshal([]int{1}) = %s, %v", b, err)
	}
	if _, err := Marshal([]struct{}{{}}); err == nil {
		t.Errorf("Marshal([]struct{}{{}}): no error for unnamed items")
	}
	if _, err := Marshal(nil); err == nil {
		t.Errorf("Marshal(nil): no error")
	}
}

type dynName struct {
	XMLName Name
}

func TestUnmarshalSkipsAndErrors(t *testing.T) {
	type T struct {
		XMLName Name   `xml:"t"`
		A       string `xml:"a"`
	}
	var v T
	in := `<?xml version="1.0"?><!-- pre --><t x="1"><z><a>no</a></z><a>yes</a><b/></t><!-- post -->`
	if err := Unmarshal([]byte(in), &v); err != nil || v.A != "yes" {
		t.Fatalf("Unmarshal = %+v, %v", v, err)
	}
	err := Unmarshal([]byte(in), &v, RejectUnknownNames(true))
	if !errors.Is(err, ErrUnknownName) {
		t.Errorf("RejectUnknownNames: %v", err)
	}
	var se *SemanticError
	if !errors.As(err, &se) || se.Name.Local != "x" {
		t.Errorf("RejectUnknownNames: error %#v", err)
	}
	if err := Unmarshal([]byte(`<u/>`), &v); err == nil || !strings.Contains(err.Error(), "expected element type <t> but have <u>") {
		t.Errorf("wrong root: %v", err)
	}
	if err := Unmarshal([]byte(``), &v); err == nil {
		t.Errorf("empty: %v", err)
	}
	if err := Unmarshal([]byte(`<t>`), &v); err == nil {
		t.Errorf("truncated: no error")
	}
	if err := Unmarshal([]byte(`<t/>`), v); err == nil {
		t.Errorf("non-pointer: no error")
	}
	var n struct {
		I int `xml:"i"`
	}
	if err := Unmarshal([]byte(`<x><i>z</i></x>`), &n); err == nil || !strings.Contains(err.Error(), "int") {
		t.Errorf("bad int: %v", err)
	}
	if err := Unmarshal([]byte(`<x><i> 12 </i></x>`), &n); err != nil || n.I != 12 {
		t.Errorf("spaced int: %d, %v", n.I, err)
	}
}

func TestInnerXMLAndAny(t *testing.T) {
	type T struct {
		Inner string         `xml:",innerxml"`
		Attrs []xmltext.Attr `xml:",any,attr"`
		Other *item          `xml:",any"`
	}
	var v T
	in := `<t a="1" b="2"><x n="5">five</x><!--c--></t>`
	if err := Unmarshal([]byte(in), &v); err != nil {
		t.Fatal(err)
	}
	if v.Inner != `<x n="5">five</x><!--c-->` {
		t.Errorf("innerxml = %q", v.Inner)
	}
	if len(v.Attrs) != 2 || v.Attrs[1].Name.Local != "b" || v.Attrs[1].Value != "2" {
		t.Errorf("any,attr = %+v", v.Attrs)
	}
	if v.Other == nil || v.Other.N != 5 || v.Other.Val != "five" {
		t.Errorf("any = %+v", v.Other)
	}
	b, err := Marshal(struct {
		XMLName struct{} `xml:"t"`
		T
	}{T: T{Inner: "<raw/>", Attrs: []xmltext.Attr{{Name: Name{Local: "q"}, Value: "1"}}}})
	if err != nil || string(b) != `<t q="1"><raw/></t>` {
		t.Errorf("Marshal = %s, %v", b, err)
	}
}

func TestOmit(t *testing.T) {
	type T struct {
		XMLName Name   `xml:"t"`
		E       string `xml:"e,omitempty"`
		Z       zeroer `xml:"z,omitzero"`
		A       int    `xml:"a,attr,omitempty"`
		P       *int   `xml:"p"`
		N       int    `xml:"n"`
	}
	b, err := Marshal(T{Z: zeroer{v: 1}})
	if err != nil || string(b) != `<t><n>0</n></t>` {
		t.Errorf("Marshal = %s, %v", b, err)
	}
	b, err = Marshal(T{}, OmitZeroFields(true))
	if err != nil || string(b) != `<t/>` {
		t.Errorf("OmitZeroFields: Marshal = %s, %v", b, err)
	}
}

type zeroer struct{ v int }

func (z zeroer) IsZero() bool { return z.v <= 1 }

// counter has MarshalerTo and UnmarshalerFrom on its pointer.
type counter struct {
	n    int
	kids []string
}

func (c *counter) MarshalXMLTo(enc *xmltext.Encoder) error {
	enc.Attr(Name{Local: "n"}, strconv.Itoa(c.n))
	for _, k := range c.kids {
		if err := MarshalEncode(enc, &kid{V: k}); err != nil {
			return err
		}
	}
	return nil
}

func (c *counter) UnmarshalXMLFrom(dec *xmltext.Decoder, start xmltext.Token) error {
	for it := start.Attrs(); it.Next(); {
		if it.Name().Local == "n" {
			c.n, _ = strconv.Atoi(string(it.Value()))
		}
	}
	for {
		var k kid
		switch err := UnmarshalDecode(dec, &k); err {
		case nil:
			c.kids = append(c.kids, k.V)
		case io.EOF: // our end tag is next
			_, err := dec.ReadToken()
			return err
		default:
			return err
		}
	}
}

type kid struct {
	XMLName struct{} `xml:"kid"`
	V       string   `xml:",chardata"`
}

func TestMethods(t *testing.T) {
	type T struct {
		XMLName Name     `xml:"t"`
		C       counter  `xml:"c"`
		CP      *counter `xml:"cp"`
	}
	in := T{XMLName: Name{Local: "t"}, C: counter{2, []string{"a", "b"}}}
	roundtrip(t, in, `<t><c n="2"><kid>a</kid><kid>b</kid></c></t>`)
}

type unbalanced struct{}

func (unbalanced) MarshalXMLTo(enc *xmltext.Encoder) error {
	return enc.BeginElement(Name{Local: "x"})
}

func TestMethodErrors(t *testing.T) {
	_, err := Marshal(unbalanced{})
	if !errors.Is(err, errUnbalanced) {
		t.Errorf("unbalanced: %v", err)
	}
}

type celsius float64

func TestFuncs(t *testing.T) {
	type T struct {
		XMLName Name    `xml:"t"`
		Temp    celsius `xml:"temp"`
		Attr    celsius `xml:"a,attr"`
		C       counter `xml:"c"`
	}
	ms := JoinMarshalers(
		MarshalFunc(func(c celsius) ([]byte, error) {
			return fmt.Appendf(nil, "%.1fC", float64(c)), nil
		}),
		MarshalToFunc(func(enc *xmltext.Encoder, c *counter) error {
			if c.n == 0 {
				return SkipFunc
			}
			return enc.Text("count " + strconv.Itoa(c.n))
		}),
	)
	us := JoinUnmarshalers(
		UnmarshalFunc(func(b []byte, c *celsius) error {
			f, err := strconv.ParseFloat(strings.TrimSuffix(string(b), "C"), 64)
			*c = celsius(f)
			return err
		}),
	)
	in := T{XMLName: Name{Local: "t"}, Temp: 21.5, Attr: -1, C: counter{n: 3}}
	b, err := Marshal(&in, WithMarshalers(ms))
	if err != nil {
		t.Fatal(err)
	}
	if want := `<t a="-1.0C"><temp>21.5C</temp><c>count 3</c></t>`; string(b) != want {
		t.Fatalf("got %s\nwant %s", b, want)
	}
	var out T
	if err := Unmarshal(b, &out, WithUnmarshalers(us)); err != nil {
		t.Fatal(err)
	}
	if out.Temp != 21.5 || out.Attr != -1 {
		t.Errorf("Unmarshal = %+v", out)
	}
	// SkipFunc falls back to the method.
	b, err = Marshal(&T{C: counter{kids: []string{"k"}}}, WithMarshalers(ms))
	if err != nil || !bytes.Contains(b, []byte(`<c n="0"><kid>k</kid></c>`)) {
		t.Errorf("SkipFunc: %s, %v", b, err)
	}
}

func TestUnmarshalDecodeStream(t *testing.T) {
	dec := xmltext.NewDecoder(strings.NewReader(`<item n="1">a</item> <item n="2">b</item>`), xmltext.AllowFragments(true))
	var got []item
	for {
		var it item
		err := UnmarshalDecode(dec, &it)
		if err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		got = append(got, it)
	}
	if want := []item{{1, "a"}, {2, "b"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestMarshalWrite(t *testing.T) {
	var b strings.Builder
	if err := MarshalWrite(&b, item{N: 1}, xmltext.WithIndent("", "  ")); err != nil {
		t.Fatal(err)
	}
	if b.String() != `<item n="1"/>` {
		t.Errorf("got %q", b.String())
	}
	var v item
	if err := UnmarshalRead(strings.NewReader(b.String()), &v); err != nil || v.N != 1 {
		t.Errorf("UnmarshalRead = %+v, %v", v, err)
	}
}

type benchDoc struct {
	XMLName Name       `xml:"feed"`
	Title   string     `xml:"title"`
	ID      string     `xml:"id"`
	Updated string     `xml:"updated"`
	Entries []benchEnt `xml:"entry"`
}

type benchEnt struct {
	ID      string  `xml:"id,attr"`
	Title   string  `xml:"title"`
	Score   float64 `xml:"score"`
	Count   int     `xml:"count"`
	Summary string  `xml:"summary"`
}

func makeBenchDoc() *benchDoc {
	d := &benchDoc{Title: "t", ID: "urn:x", Updated: "2026"}
	for i := range 20 {
		d.Entries = append(d.Entries, benchEnt{ID: strconv.Itoa(i), Title: "entry", Score: 1.5, Count: i, Summary: "some summary text"})
	}
	return d
}

func TestAllocations(t *testing.T) {
	testenv.SkipIfOptimizationOff(t)
	if race.Enabled {
		t.Skip("skipping malloc count under race detector: sync.Pool drops items")
	}
	d := makeBenchDoc()
	Marshal(d)
	if n := testing.AllocsPerRun(20, func() { Marshal(d) }); n > 1 {
		t.Errorf("Marshal: %v allocs, want <= 1", n)
	}
	b, _ := Marshal(d)
	var out benchDoc
	Unmarshal(b, &out)
	// The strings of the fields, plus growing the slice is reused.
	if n := testing.AllocsPerRun(20, func() {
		out.Entries = out.Entries[:0]
		Unmarshal(b, &out)
	}); n > 3*20+3+2 {
		t.Errorf("Unmarshal: %v allocs", n)
	}
}

func BenchmarkMarshal(b *testing.B) {
	d := makeBenchDoc()
	b.ReportAllocs()
	for b.Loop() {
		Marshal(d)
	}
}

func BenchmarkUnmarshal(b *testing.B) {
	in, _ := Marshal(makeBenchDoc())
	b.ReportAllocs()
	b.SetBytes(int64(len(in)))
	for b.Loop() {
		var out benchDoc
		Unmarshal(in, &out)
	}
}

func TestNestedInnerXML(t *testing.T) {
	type inner struct {
		Raw string `xml:",innerxml"`
		B   string `xml:"b"`
	}
	type outer struct {
		Raw string `xml:",innerxml"`
		In  inner  `xml:"in"`
		C   string `xml:"c"`
	}
	in := `<o><in><b>x</b><i/></in><c>y</c></o>`
	var v outer
	if err := Unmarshal([]byte(in), &v); err != nil {
		t.Fatal(err)
	}
	want := outer{Raw: `<in><b>x</b><i/></in><c>y</c>`, In: inner{Raw: `<b>x</b><i/>`, B: "x"}, C: "y"}
	if v != want {
		t.Errorf("got  %+v\nwant %+v", v, want)
	}
}

type recTree struct {
	Name string    `xml:"name,attr"`
	Kids []recTree `xml:"node"`
	Next *recTree  `xml:"next"`
	Alt  *recAlt   `xml:"alt"`
}

type recAlt struct {
	Back *recTree `xml:"back"`
}

// Recursive types, directly, through a slice, a pointer and another
// struct, round-trip; their arshalers are looked up once per field.
func TestRecursiveTypes(t *testing.T) {
	in := recTree{
		Name: "a",
		Kids: []recTree{{Name: "b"}, {Name: "c", Kids: []recTree{{Name: "d"}}}},
		Next: &recTree{Name: "e"},
		Alt:  &recAlt{Back: &recTree{Name: "f"}},
	}
	b, err := Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out recTree
	if err := Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Errorf("round trip of %s:\ngot  %+v\nwant %+v", b, out, in)
	}
}

func TestSliceImplicitXMLName(t *testing.T) {
	type item struct {
		XMLName struct{} `xml:"urn:x item"`
		V       string   `xml:",chardata"`
	}
	type list struct{ Items []*item }
	in := list{[]*item{{V: "yes"}}}
	b, err := Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var got list
	if err := Unmarshal(b, &got); err != nil || !reflect.DeepEqual(got, in) {
		t.Fatalf("%s: %+v, %v", b, got, err)
	}
}

func TestUnexportedEmbeddedPointer(t *testing.T) {
	type hidden struct{ V string }
	type outer struct{ *hidden }
	data := []byte("<outer><V>ok</V></outer>")
	var v outer
	var se *SemanticError
	if err := Unmarshal(data, &v); !errors.As(err, &se) {
		t.Fatalf("want SemanticError, got %v", err)
	}
	v.hidden = new(hidden)
	if err := Unmarshal(data, &v); err != nil || v.V != "ok" {
		t.Fatalf("initialized pointer: %q, %v", v.V, err)
	}
}

func TestByteArrayOverflow(t *testing.T) {
	a := [2]byte{'o', 'k'}
	if err := Unmarshal([]byte("<a>한</a>"), &a); err == nil || string(a[:]) != "ok" {
		t.Fatalf("overflow: %q, %v", a, err)
	}
	if err := Unmarshal([]byte("<a>a</a>"), &a); err != nil || a != [2]byte{'a', 0} {
		t.Fatalf("short: %q, %v", a, err)
	}
}

func TestInnerXMLDuringCapture(t *testing.T) {
	type raw []byte
	type child struct {
		B *raw `xml:",innerxml"`
	}
	var v struct {
		B     raw   `xml:",innerxml"`
		Child child `xml:"c"`
	}
	const doc = "<a><c>ok</c></a>"
	d := xmltext.NewDecoder(strings.NewReader(doc))
	d.StartCapture()
	defer d.StopCapture()
	if err := UnmarshalDecode(d, &v); err != nil {
		t.Fatal(err)
	}
	if string(v.B) != "<c>ok</c>" || v.Child.B == nil || string(*v.Child.B) != "ok" {
		t.Fatalf("innerxml: %+v", v)
	}
	if got := string(d.Captured(0, d.CaptureLen())); got != doc {
		t.Fatalf("capture: %q", got)
	}
}

func TestRawTextOverrides(t *testing.T) {
	type secret string
	type message struct {
		Body    secret `xml:",cdata"`
		Comment []byte `xml:",comment"`
	}
	m := message{"private", []byte("hidden")}
	b, err := Marshal(m, WithMarshalers(JoinMarshalers(
		MarshalFunc(func(secret) ([]byte, error) { return []byte("body"), nil }),
		MarshalFunc(func([]byte) ([]byte, error) { return []byte("note"), nil }),
	)))
	if err != nil || string(b) != "<message><![CDATA[body]]><!--note--></message>" {
		t.Fatalf("%s, %v", b, err)
	}
	err = Unmarshal(b, &m, WithUnmarshalers(JoinUnmarshalers(
		UnmarshalFunc(func(b []byte, v *secret) error { *v = secret("read " + string(b)); return nil }),
		UnmarshalFunc(func(b []byte, v *[]byte) error { *v = append([]byte("read "), b...); return nil }),
	)))
	if err != nil || m.Body != "read body" || string(m.Comment) != "read note" {
		t.Fatalf("%+v, %v", m, err)
	}
}

func TestInvalidFieldTypes(t *testing.T) {
	type item struct {
		XMLName Name `xml:"urn:test item"`
	}
	type list struct {
		Items []item `xml:"other"`
	}
	type array struct {
		Items [1]*item `xml:"other"`
	}
	type raw struct {
		Value int `xml:",innerxml"`
	}
	for _, v := range []any{&list{}, &array{}, &raw{42}} {
		if _, err := Marshal(v); err == nil {
			t.Errorf("Marshal accepted %T", v)
		}
		if err := Unmarshal([]byte("<root/>"), v); err == nil {
			t.Errorf("Unmarshal accepted %T", v)
		}
	}
}

func TestRecursiveEmbedding(t *testing.T) {
	type Node struct {
		*Node
		Value string
	}
	roundtrip(t, Node{Value: "ok"}, "<Node><Value>ok</Value></Node>")
}

func TestSkipAfterPendingAttr(t *testing.T) {
	type value struct {
		XMLName struct{} `xml:"urn:n n"`
	}
	f := MarshalToFunc(func(e *xmltext.Encoder, _ value) error {
		if err := e.Attr(Name{Local: "extra"}, "yes"); err != nil {
			return err
		}
		return SkipFunc
	})
	if _, err := Marshal(value{}, WithMarshalers(f)); !errors.Is(err, errSkipMisplace) {
		t.Fatalf("got %v", err)
	}
}

func TestOmitZeroContent(t *testing.T) {
	type number struct {
		N       int `xml:",chardata"`
		Comment int `xml:",comment"`
	}
	b, err := Marshal(number{}, OmitZeroFields(true))
	if err != nil || string(b) != "<number/>" {
		t.Fatalf("%s, %v", b, err)
	}
}

func TestNonByteArray(t *testing.T) {
	type pair struct{ A [2]int }
	b, err := Marshal(pair{[2]int{1, 2}})
	if err != nil || string(b) != "<pair><A>1</A><A>2</A></pair>" {
		t.Fatalf("%s, %v", b, err)
	}
	if err := Unmarshal(b, &pair{}); !errors.Is(err, errUnsupported) {
		t.Fatalf("got %v", err)
	}
}

func TestMarshalResultOwnership(t *testing.T) {
	type doc struct {
		Text string `xml:",chardata"`
	}
	for _, n := range []int{32, maxPooled - len("<doc></doc>"), maxPooled + 1} {
		text := strings.Repeat("a", n)
		first, err := Marshal(doc{text})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Marshal(doc{strings.Repeat("b", n)}); err != nil {
			t.Fatal(err)
		}
		if string(first) != "<doc>"+text+"</doc>" {
			t.Errorf("later Marshal overwrote result for %d bytes of text", n)
		}
	}
}

func TestRecursivePointerType(t *testing.T) {
	type ptr *ptr
	type node struct{ Next ptr }
	type raw struct {
		Data ptr `xml:",innerxml"`
	}
	var p ptr
	for _, v := range []any{&node{}, &raw{}, &p} {
		if _, err := Marshal(v); err == nil {
			t.Errorf("Marshal accepted %T", v)
		}
		if err := Unmarshal([]byte("<r/>"), v); err == nil {
			t.Errorf("Unmarshal accepted %T", v)
		}
	}
}

func TestStreamingLimits(t *testing.T) {
	type root struct{ Value int }
	frag := xmltext.AllowFragments(true)
	one, two := xmltext.MaxDepth(1), xmltext.MaxDepth(2)
	e := xmltext.NewEncoder(io.Discard, frag, one)
	if err := MarshalEncode(e, root{}, two); err != nil {
		t.Fatal(err)
	}
	if err := MarshalEncode(e, root{}); err == nil {
		t.Error("encoder depth limit not restored")
	}
	if err := MarshalEncode(xmltext.NewEncoder(io.Discard), root{}, one); err == nil {
		t.Error("encoder ignored depth limit")
	}
	for _, tc := range []struct {
		doc             string
		strict, relaxed Options
	}{
		{"<root><Value>1</Value></root>", one, two},
		{`<root a="1" b="2"/>`, xmltext.MaxAttributes(1), xmltext.MaxAttributes(0)},
	} {
		d := xmltext.NewDecoder(strings.NewReader(tc.doc+tc.doc), frag, tc.strict)
		if err := UnmarshalDecode(d, new(root), tc.relaxed); err != nil {
			t.Fatal(err)
		}
		if err := UnmarshalDecode(d, new(root)); err == nil {
			t.Errorf("decoder limit not restored for %s", tc.doc)
		}
		d = xmltext.NewDecoderBytes([]byte(tc.doc))
		if err := UnmarshalDecode(d, new(root), tc.strict); err == nil {
			t.Errorf("decoder ignored limit for %s", tc.doc)
		}
	}
}

func TestSkipAfterEndToken(t *testing.T) {
	u := UnmarshalFromFunc(func(d *xmltext.Decoder, _ xmltext.Token, _ *string) error {
		if _, err := d.ReadToken(); err != nil {
			return err
		}
		return SkipFunc
	})
	for _, doc := range []string{"<r/>", "<r></r>"} {
		if err := Unmarshal([]byte(doc), new(string), WithUnmarshalers(u)); !errors.Is(err, errSkipMisplace) {
			t.Errorf("%s: %v", doc, err)
		}
	}
}

type crossesBoundary struct{}

func (crossesBoundary) MarshalXMLTo(e *xmltext.Encoder) error {
	if err := e.EndElement(); err != nil {
		return err
	}
	return e.BeginElement(Name{Local: "A"})
}

func (crossesBoundary) UnmarshalXMLFrom(d *xmltext.Decoder, _ xmltext.Token) error {
	if _, err := d.ReadToken(); err != nil {
		return err
	}
	// Attempt to consume both tokens of a self-closing sibling.
	if _, err := d.ReadToken(); err != nil {
		return err
	}
	_, err := d.ReadToken()
	return err
}

func TestCallbackElementBoundary(t *testing.T) {
	type root struct {
		A crossesBoundary
		B string
	}
	m := MarshalToFunc(func(e *xmltext.Encoder, v crossesBoundary) error { return v.MarshalXMLTo(e) })
	u := UnmarshalFromFunc(func(d *xmltext.Decoder, _ xmltext.Token, _ *crossesBoundary) error {
		if _, err := d.ReadToken(); err != nil {
			return err
		}
		return d.SkipElement()
	})
	for _, opts := range [][]Options{nil, {WithMarshalers(m), WithUnmarshalers(u)}} {
		if b, err := Marshal(root{}, opts...); err == nil {
			t.Errorf("closed enclosing element: %s", b)
		}
		d := xmltext.NewDecoderBytes([]byte("<root><A/><B/></root>"))
		if err := UnmarshalDecode(d, new(root), opts...); err == nil || d.InputOffset() != int64(len("<root><A/>")) {
			t.Errorf("read sibling: offset %d, err %v", d.InputOffset(), err)
		}
	}
}

func TestAnyAttrNamespaceOrder(t *testing.T) {
	for _, in := range []string{
		`<root xmlns:p="urn:x" p:a="1"/>`,
		`<root xmlns:ns1="urn:y" xmlns:p="urn:x" p:a="1" ns1:b="2"/>`,
	} {
		var v struct {
			XMLName xmltext.Name   `xml:"root"`
			A       string         `xml:"urn:x a,attr"`
			Rest    []xmltext.Attr `xml:",any,attr"`
		}
		if err := Unmarshal([]byte(in), &v); err != nil {
			t.Fatal(err)
		}
		if got, err := Marshal(v); err != nil || string(got) != in {
			t.Errorf("Marshal = %s, %v; want %s", got, err, in)
		}
	}
}

func TestLeafText(t *testing.T) {
	for _, body := range []string{"a&amp;b", "<![CDATA[a&b]]>", "a<skip/>&amp;b"} {
		var got string
		in := "<r>" + body + "</r>"
		if err := Unmarshal([]byte(in), &got); err != nil || got != "a&b" {
			t.Fatalf("%s: %q, %v", in, got, err)
		}
	}
	got := "unchanged"
	if err := Unmarshal([]byte("<r>text</wrong>"), &got); err == nil || got != "unchanged" {
		t.Fatalf("bad end tag: %q, %v", got, err)
	}
}

func TestJoinedRepresentations(t *testing.T) {
	type value struct{ S string }
	type doc struct {
		A value `xml:"a,attr"`
		B value `xml:"b"`
	}
	m := JoinMarshalers(
		MarshalToFunc(func(*xmltext.Encoder, value) error { return SkipFunc }),
		MarshalFunc(func(value) ([]byte, error) { return nil, SkipFunc }),
		MarshalFunc(func(v value) ([]byte, error) { return []byte(v.S), nil }),
	)
	u := JoinUnmarshalers(
		UnmarshalFromFunc(func(*xmltext.Decoder, xmltext.Token, *value) error { return SkipFunc }),
		UnmarshalFunc(func([]byte, *value) error { return SkipFunc }),
		UnmarshalFunc(func(b []byte, v *value) error { v.S = string(b); return nil }),
	)
	want := doc{value{"one"}, value{"two"}}
	roundtrip(t, want, `<doc a="one"><b>two</b></doc>`, WithMarshalers(m), WithUnmarshalers(u))

	type list struct{ Item []int }
	skip := MarshalFunc(func([]int) ([]byte, error) { return nil, SkipFunc })
	roundtrip(t, list{[]int{1, 2}}, `<list><Item>1</Item><Item>2</Item></list>`, WithMarshalers(skip))
}

func TestEmbeddedXMLName(t *testing.T) {
	type Base struct {
		XMLName struct{} `xml:"item"`
	}
	type Item struct {
		Base
		Value string
		Next  *Item `xml:",omitempty"`
	}
	type Box struct{ Item Item }
	want := Box{Item: Item{Value: "ok"}}
	roundtrip(t, want, `<Box><item><Value>ok</Value></item></Box>`)
	type Other struct {
		XMLName struct{} `xml:"other"`
	}
	type Both struct {
		Base
		Other
		Value string
	}
	type Pair struct{ Both Both }
	roundtrip(t, Pair{Both{Value: "ok"}}, `<Pair><item><Value>ok</Value></item></Pair>`)
}

func TestBufferReuse(t *testing.T) {
	var buf bytes.Buffer
	for _, want := range []string{"one", "two"} {
		buf.WriteString("<x>" + want + "</x>")
		var got string
		if err := UnmarshalRead(&buf, &got); err != nil || got != want || buf.Len() != 0 {
			t.Fatalf("got %q, %v, remaining %q", got, err, buf.String())
		}
	}
}

func TestDecodeEntityScope(t *testing.T) {
	d := xmltext.NewDecoder(strings.NewReader("<a>&x;&y;</a><b>&x;</b>"), xmltext.AllowFragments(true), xmltext.WithEntities(map[string]string{"x": "old"}))
	var got string
	if err := UnmarshalDecode(d, &got, xmltext.WithEntities(map[string]string{"x": "new"}), xmltext.AllowUnknownEntities(true)); err != nil || got != "new&y;" {
		t.Fatalf("override: %q, %v", got, err)
	}
	if err := UnmarshalDecode(d, &got); err != nil || got != "old" {
		t.Fatalf("restore: %q, %v", got, err)
	}
}

func TestEncodeIndentScope(t *testing.T) {
	type doc struct{ N int }
	var b bytes.Buffer
	e := xmltext.NewEncoder(&b, xmltext.AllowFragments(true))
	if err := MarshalEncode(e, doc{1}, xmltext.WithIndent("", "  ")); err != nil {
		t.Fatal(err)
	}
	if err := MarshalEncode(e, doc{2}); err != nil {
		t.Fatal(err)
	}
	if err := e.Close(); err != nil || b.String() != "<doc>\n  <N>1</N>\n</doc><doc><N>2</N></doc>" {
		t.Fatalf("%q, %v", b.String(), err)
	}
}

type indentParent struct{}

func (indentParent) MarshalXMLTo(e *xmltext.Encoder) error {
	type Child struct{ N int }
	return MarshalEncode(e, Child{1}, xmltext.WithIndent("", ""))
}

func TestChildIndentOverride(t *testing.T) {
	type Root struct {
		P    indentParent
		Next int
	}
	got, err := Marshal(Root{}, xmltext.WithIndent("", "  "))
	const want = `<Root>
  <P><Child><N>1</N></Child>
  </P>
  <Next>0</Next>
</Root>`
	if err != nil || string(got) != want {
		t.Fatalf("%s, %v", got, err)
	}
}

func TestSkipAfterElementText(t *testing.T) {
	type item struct{ N int }
	u := JoinUnmarshalers(
		UnmarshalFunc(func([]byte, *item) error { return SkipFunc }),
		UnmarshalFunc(func([]byte, *[]int) error { return SkipFunc }),
	)
	for _, dst := range []any{new(item), new([]int)} {
		if err := Unmarshal([]byte("<x>1</x>"), dst, WithUnmarshalers(u)); !errors.Is(err, errSkipMisplace) {
			t.Errorf("%T: %v", dst, err)
		}
	}
	var attr struct {
		X item `xml:"x,attr"`
	}
	if err := Unmarshal([]byte(`<r x="1"/>`), &attr, WithUnmarshalers(u)); !errors.Is(err, errNotText) {
		t.Errorf("attribute: %v", err)
	}
}

func TestInvalidAnyAttr(t *testing.T) {
	type invalid struct {
		Extra []string `xml:",any,attr"`
	}
	var v invalid
	_, err := Marshal(v)
	for _, err := range []error{err, Unmarshal([]byte(`<invalid x="1"/>`), &v)} {
		if err == nil || !strings.Contains(err.Error(), "invalid.Extra") {
			t.Errorf("got %v, want invalid.Extra error", err)
		}
	}
}

func TestGenericElementName(t *testing.T) {
	type Box[T any] struct{}
	if b, err := Marshal(Box[int]{}); err != nil || string(b) != "<Box/>" {
		t.Fatalf("got %q, %v", b, err)
	}
}

func TestMarshalWriteNil(t *testing.T) {
	if err := MarshalWrite(nil, 1); err == nil {
		t.Fatal("expected nil writer error")
	}
}

func TestUnmarshalEndTag(t *testing.T) {
	check := func(err error, offset int64) {
		t.Helper()
		var syn *xmltext.SyntaxError
		if !errors.As(err, &syn) || syn.Offset != offset || syn.Msg != "unexpected end element </a>" {
			t.Errorf("got %v, want stray </a> syntax error at %d", err, offset)
		}
	}
	var v string
	check(Unmarshal([]byte("</a>"), &v), 0)
	check(UnmarshalRead(strings.NewReader("</a>"), &v), 0)

	d := xmltext.NewDecoder(strings.NewReader("<a/></a>"), xmltext.AllowFragments(true))
	if err := UnmarshalDecode(d, &v); err != nil {
		t.Fatal(err)
	}
	if d.StackDepth() != 1 || export.OpenDepth(d) != 0 {
		t.Fatalf("after </a>: stack depth %d, open depth %d", d.StackDepth(), export.OpenDepth(d))
	}
	check(UnmarshalDecode(d, &v), 4)

	d.ResetBytes([]byte("<r><a/></r>"))
	if _, err := d.ReadToken(); err != nil {
		t.Fatal(err)
	}
	if err := UnmarshalDecode(d, &v); err != nil {
		t.Fatal(err)
	}
	if err := UnmarshalDecode(d, &v); err != io.EOF {
		t.Fatalf("inside r: %v, want EOF", err)
	}
	if tok, err := d.ReadToken(); err != nil || tok.Kind() != xmltext.EndElement || tok.Name().Local != "r" {
		t.Fatalf("expected unread </r>, got %v, %v", tok.Kind(), err)
	}

	var c counter
	if err := Unmarshal([]byte("<c><kid>x</kid></c>"), &c); err != nil || !reflect.DeepEqual(c.kids, []string{"x"}) {
		t.Fatalf("UnmarshalXMLFrom: kids %v, error %v", c.kids, err)
	}
}
