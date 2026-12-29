// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xml_test

import (
	"bytes"
	std "encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/go-xml-experiment/xml"
	v1 "github.com/go-xml-experiment/xml/v1"
	"github.com/go-xml-experiment/xml/xmltext"
)

type charEntry struct {
	Path string `xml:"path,attr"`
	Text string `xml:",chardata"`
}

type Entry struct {
	XMLName struct{} `xml:"entry"`
	Path    string   `xml:"path,attr"`
}

func ExampleMarshal() {
	b, err := xml.Marshal(Entry{Path: "bad-\x01-file"}, xmltext.ReplaceInvalidCharacters(true))
	fmt.Println(string(b), err)
	// Output: <entry path="bad-�-file"/> <nil>
}

var replace = xmltext.ReplaceInvalidCharacters(true)

func TestReplacementFilename(t *testing.T) {
	in := Entry{Path: "bad-\x01-file"}
	if _, err := xml.Marshal(in); err == nil {
		t.Fatal("strict accepted control")
	}
	for _, marshal := range []func(any) ([]byte, error){v1.Marshal, func(v any) ([]byte, error) { return xml.Marshal(v, replace) }} {
		b, err := marshal(in)
		var got Entry
		if err != nil || xml.Unmarshal(b, &got) != nil || got.Path != "bad-�-file" {
			t.Fatalf("%q %v", b, err)
		}
	}
}

func checkCharacters(t *testing.T, s string, attr bool) {
	t.Helper()
	in := charEntry{Text: s}
	if attr {
		in = charEntry{Path: s}
	}
	ref, err := std.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var want, got charEntry
	if err := xml.Unmarshal(ref, &want); err != nil {
		t.Fatal(err)
	}
	b, err := xml.Marshal(in, replace)
	if err != nil || len(b) > 6*len(s)+64 {
		t.Fatalf("size %d: %v", len(b), err)
	}
	if err := xml.Unmarshal(b, &got); err != nil || got != want {
		t.Fatalf("input %.80q: got %.80q want %.80q: %v", s, got, want, err)
	}
	strict, err := xml.Marshal(in)
	if (err == nil) != (in == want) || err == nil && !bytes.Equal(strict, b) {
		t.Fatalf("strict %.80q: %v", s, err)
	}
}

func TestCharacterBoundaries(t *testing.T) {
	cases := []string{"", "\t\r\n", "\u007f\u0080\u009f\ud7ff\ue000\ufdd0\ufffd\U00010000\U0001ffff\U0010ffff", "\ufffe\uffff", "\xff\xfe", "\xe2\x82", "\xc0\xaf", "\xed\xa0\x80", "\xf4\x90\x80\x80", "\x00<&\"\x01]]>🌐\xff"}
	for i := 0; i < 32; i++ {
		cases = append(cases, string(rune(i)))
	}
	for _, n := range []int{15, 16, 17, 4095, 4096, 4097, 32767, 32768, 1 << 20} {
		cases = append(cases, strings.Repeat("x", n)+"\xff界\x00")
	}
	for _, s := range cases {
		checkCharacters(t, s, false)
		checkCharacters(t, s, true)
	}
}
func FuzzCharacterText(f *testing.F)      { fuzzCharacters(f, false) }
func FuzzCharacterAttribute(f *testing.F) { fuzzCharacters(f, true) }
func fuzzCharacters(f *testing.F, attr bool) {
	for _, s := range []string{"", "bad-\x01-file", "🌐\xff\xff<&]]>\"\r\n", "\ufffe\xed\xa0\x80"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) <= 1<<20 {
			checkCharacters(t, s, attr)
		}
	})
}

func TestReplacementScope(t *testing.T) {
	bad := charEntry{Text: "a\x01"}
	off := xmltext.ReplaceInvalidCharacters(false)
	e := xmltext.NewEncoder(io.Discard, xmltext.AllowFragments(true))
	if err := xml.MarshalEncode(e, bad, off, replace); err != nil {
		t.Fatal(err)
	}
	if err := xml.MarshalEncode(e, bad); err == nil {
		t.Fatal("override leaked")
	}
	e.Reset(io.Discard, replace)
	if err := xml.MarshalEncode(e, bad, off); err == nil {
		t.Fatal("override ignored")
	}
	e.Reset(io.Discard, replace)
	if err := xml.MarshalEncode(e, bad); err != nil {
		t.Fatal(err)
	}
	e.Reset(io.Discard)
	if err := xml.MarshalEncode(e, bad); err == nil {
		t.Fatal("reset leaked")
	}
	for _, s := range []string{"<x>\x01</x>", "<x>&#1;</x>", "<x>\xff</x>", "<x>&bad;</x>"} {
		if xml.Unmarshal([]byte(s), new(charEntry), replace) == nil {
			t.Fatal("accepted", s)
		}
	}
	for i := 0; i < 8; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			for range 100 {
				if _, err := xml.Marshal(bad, xml.JoinOptions(off, replace)); err != nil {
					t.Fatal(err)
				}
				if _, err := xml.Marshal(bad); err == nil {
					t.Fatal("pool leaked")
				}
			}
		})
	}
}

type shortWriter struct{ err error }

func (w shortWriter) Write(p []byte) (int, error) { return len(p) - 1, w.err }

func TestReplacementWrite(t *testing.T) {
	type record struct {
		Items []any `xml:"item"`
	}
	in := record{[]any{&charEntry{Text: "a\xff"}}}
	var b bytes.Buffer
	fn := xml.MarshalToFunc(func(e *xmltext.Encoder, c *charEntry) error { return e.Text(c.Text) })
	if err := xml.MarshalWrite(&b, in, replace, xml.WithMarshalers(fn)); err != nil || !strings.Contains(b.String(), "a�") {
		t.Fatalf("%q %v", b.String(), err)
	}
	for _, cause := range []error{nil, io.ErrClosedPipe} {
		want := cause
		if want == nil {
			want = io.ErrShortWrite
		}
		if err := xml.MarshalWrite(shortWriter{cause}, in, replace); !errors.Is(err, want) {
			t.Fatal(err)
		}
	}
}

func TestReplacementBytes(t *testing.T) {
	type node struct {
		Attr    []byte `xml:"a,attr"`
		Text    []byte `xml:",chardata"`
		Section []byte `xml:",cdata"`
		Raw     []byte `xml:",innerxml"`
	}
	for _, s := range []string{"", "\xff<&\x01"} {
		data := []byte(s)
		in := node{Attr: data, Text: data, Section: data}
		out, err := xml.Marshal(in, replace)
		if err != nil || string(data) != s {
			t.Fatalf("%q %v", data, err)
		}
		var got charEntry
		if err := xml.Unmarshal(out, &got); err != nil || s != "" && got.Text != "�<&��<&�" {
			t.Fatalf("%s %v", out, err)
		}
	}
	if _, err := xml.Marshal(node{Raw: []byte("<x/>")}, replace); err == nil {
		t.Fatal("accepted raw XML")
	}
}
