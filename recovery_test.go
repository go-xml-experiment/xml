// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xml_test

import (
	"bytes"
	std "encoding/xml"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/go-xml-experiment/xml"
	"github.com/go-xml-experiment/xml/xmltext"
)

var recovery = xmltext.RecoverInvalidCharacters(true)

func ExampleUnmarshal_recoverInvalidCharacters() {
	var entry Entry
	err := xml.Unmarshal([]byte("<entry path=\"bad-\x01-file\"/>"), &entry, xmltext.RecoverInvalidCharacters(true))
	fmt.Println(entry.Path, err)
	// Output: bad-�-file <nil>
}

func TestRecoverCharacters(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"bad-\x01-file", "bad-�-file"},
		{"bad-\x1b-file", "bad-�-file"},
		{"bad-\x0b-file", "bad-�-file"},
		{"\x00\xff\xfe", "���"},
		{"\ufffe\uffff", "��"},
		{"\xed\xa0\x80\xc0\xaf\xe2\x82", "�������"},
		{"\u007f\u0085\ufffd\ufdd0\U0010ffff", "\u007f\u0085\ufffd\ufdd0\U0010ffff"},
	} {
		for _, mode := range []xml.Options{{}, xmltext.Permissive(true), xmltext.Loose(true)} {
			in := []byte(`<x path="` + tc.in + `&amp;">&lt;` + tc.in + "<![CDATA[" + tc.in + "]]></x>")
			orig := bytes.Clone(in)
			var got charEntry
			if err := xml.Unmarshal(in, &got, mode); (err == nil) != (tc.in == tc.want) {
				t.Fatalf("default %q: %v", tc.in, err)
			}
			got = charEntry{}
			if err := xml.Unmarshal(in, &got, mode, recovery); err != nil || got.Path != tc.want+"&" || got.Text != "<"+tc.want+tc.want || !bytes.Equal(orig, in) {
				t.Fatalf("%q: %q %v", tc.in, got, err)
			}
		}
	}
}

func TestRecoveryBoundaries(t *testing.T) {
	for _, bad := range []string{
		"<a\x01/>",
		"<x a\xff='x'/>",
		"<x xmlns='bad\x01'/>",
		"<x xmlns:p='&amp;\xff'/>",
		"<x p:a='x'/>",
		"<x a='1' a='2'/>",
		"<x a='\x01<'/>",
		"<x>\xff]]></x>",
		"<x>\x01</y>",
		"<x>\xff&#x1;</x>",
		"<x a='&#0;'/>",
		"<x>&unknown;\x00</x>",
		"<x><!--\xff--></x>",
		"<x><?pi \x01?></x>",
		"\x00<x/>",
	} {
		for _, split := range []bool{false, true} {
			if err := xml.Unmarshal([]byte(bad), new(charEntry), recovery, xmltext.SplitText(split)); err == nil {
				t.Errorf("accepted %q split=%v", bad, split)
			}
		}
	}
	for _, mode := range []xml.Options{xmltext.Permissive(true), xmltext.Loose(true)} {
		for _, s := range []string{"<x>&#x1;</x>", "<x xmlns:p='bad\x01'/>"} {
			if xml.Unmarshal([]byte(s), new(charEntry), mode, recovery) == nil {
				t.Errorf("accepted %q", s)
			}
		}
	}
	if _, err := xml.Marshal(charEntry{Text: "\xff"}, recovery); err == nil {
		t.Error("recovery affected encoder")
	}
}

func TestRecoveryStream(t *testing.T) {
	for _, n := range []int{14, 15, 16, 4095, 32766, 32767, 32768} {
		p := strings.Repeat("a", n)
		s := p + "\uffff界\xff\r\n\x00"
		want := p + "�界�\n�"
		in := "<x>" + s + "<![CDATA[" + s + "]]></x>"
		var got charEntry
		if err := xml.UnmarshalRead(iotest.OneByteReader(strings.NewReader(in)), &got, recovery, xmltext.SplitText(true)); err != nil || got.Text != want+want {
			t.Fatalf("n=%d len=%d: %v", n, len(got.Text), err)
		}
	}
	var raw struct {
		Text  string `xml:",chardata"`
		Inner string `xml:",innerxml"`
	}
	if err := xml.Unmarshal([]byte("<x>\x01</x>"), &raw, recovery); err != nil || raw.Text != "�" || raw.Inner != "\x01" {
		t.Fatalf("%q %v", raw, err)
	}
	if xml.Unmarshal([]byte("<x>\xff\xff\xff\xff\xff</x>"), new(charEntry), recovery, xmltext.MaxTokenSize(4)) == nil {
		t.Error("token limit bypassed")
	}
}

func TestRecoveryScope(t *testing.T) {
	const in = "<x>\x01</x>"
	off := xmltext.RecoverInvalidCharacters(false)
	d := xmltext.NewDecoderBytes([]byte(in+in), xmltext.AllowFragments(true))
	if err := xml.UnmarshalDecode(d, new(charEntry), xml.JoinOptions(off, recovery)); err != nil || d.InputOffset() != int64(len(in)) {
		t.Fatalf("offset %d: %v", d.InputOffset(), err)
	}
	if xml.UnmarshalDecode(d, new(charEntry)) == nil {
		t.Fatal("override leaked")
	}
	d.Reset(strings.NewReader(in), recovery)
	if xml.UnmarshalDecode(d, new(charEntry), off) == nil {
		t.Fatal("override ignored")
	}
	d.ResetBytes([]byte(in), recovery)
	if err := xml.UnmarshalDecode(d, new(charEntry)); err != nil {
		t.Fatal(err)
	}
	d.ResetBytes([]byte(in))
	if xml.UnmarshalDecode(d, new(charEntry)) == nil {
		t.Fatal("reset leaked")
	}
	for range 4 {
		t.Run("pool", func(t *testing.T) {
			t.Parallel()
			for range 100 {
				if err := xml.Unmarshal([]byte(in), new(charEntry), recovery); err != nil {
					t.Fatal(err)
				}
				if xml.Unmarshal([]byte(in), new(charEntry)) == nil {
					t.Fatal("pool leaked")
				}
			}
		})
	}
}

func FuzzRecoverCharacters(f *testing.F) {
	for _, s := range []string{"", "bad-\x01-file", "<&\xff\r\n\t\x00]]>", "\ufffe\uffff\xed\xa0\x80", "🌐\xe2\x82"} {
		f.Add(s)
	}
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "\r", "&#13;", "\n", "&#10;", "\t", "&#9;")
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 1<<18 {
			return
		}
		ref, err := std.Marshal(charEntry{Path: s, Text: s})
		if err != nil {
			t.Fatal(err)
		}
		var want, got charEntry
		if err := xml.Unmarshal(ref, &want); err != nil {
			t.Fatal(err)
		}
		v := esc.Replace(s)
		in := []byte(`<x path="` + v + `">` + v + "</x>")
		if err := xml.Unmarshal(in, &got, recovery); err != nil || got != want {
			t.Fatalf("%.80q got %.80q want %.80q: %v", s, got, want, err)
		}
		if err := xml.Unmarshal(in, new(charEntry)); (err == nil) != (s == want.Text) {
			t.Fatalf("strict %.80q: %v", s, err)
		}
	})
}

func BenchmarkRecoverCharacters(b *testing.B) {
	for _, c := range []struct{ name, s string }{{"valid", strings.Repeat("a", 1024)},
		{"sparse", strings.Repeat("a", 1023) + "\x01"},
		{"dense", strings.Repeat("\xff", 1024)}} {
		for _, enabled := range []bool{false, true} {
			if !enabled && c.name != "valid" {
				continue
			}
			b.Run(fmt.Sprintf("%s/recover=%t", c.name, enabled), func(b *testing.B) {
				in := []byte(`<x path="` + c.s + `">` + c.s + "</x>")
				opt := xmltext.RecoverInvalidCharacters(enabled)
				d := xmltext.NewDecoderBytes(in, opt)
				b.ReportAllocs()
				b.SetBytes(int64(len(in)))
				for b.Loop() {
					d.ResetBytes(in, opt)
					for {
						_, err := d.ReadToken()
						if err == io.EOF {
							break
						}
						if err != nil {
							b.Fatal(err)
						}
					}
				}
			})
		}
	}
}
