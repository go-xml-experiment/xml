// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xml_test

import (
	std "encoding/xml"
	"io"
	"strings"
	"testing"

	"github.com/go-xml-experiment/xml"
	v1 "github.com/go-xml-experiment/xml/v1"
	"github.com/go-xml-experiment/xml/xmltext"
)

func BenchmarkCharacters(b *testing.B) {
	type entries struct {
		Entries []charEntry `xml:"entry"`
	}
	batch := entries{make([]charEntry, 1000)}
	for i := range batch.Entries {
		batch.Entries[i].Path = "src/file.go"
	}
	for _, tc := range []struct {
		name, s string
		invalid bool
	}{
		{"short", "src/file.go", false},
		{"long", strings.Repeat("a", 255), false},
		{"unicode", strings.Repeat("한국語🌐", 64), false},
		{"escaped", "a<&\"\t\r", false},
		{"text", strings.Repeat("<&]]>", 200), false},
		{"1K", strings.Repeat("a", 1024), false},
		{"64K", strings.Repeat("a", 65536), false},
		{"1M", strings.Repeat("a", 1<<20), false},
		{"batch", "", false},
		{"stream", strings.Repeat("x&", 512), false},
		{"sparse", strings.Repeat("a", 1023) + "\x01", true},
		{"dense", strings.Repeat("\x01", 1024), true},
		{"malformed", strings.Repeat("\xff\xc0", 512), true},
	} {
		var v any = charEntry{Path: tc.s}
		n := len(tc.s)
		switch tc.name {
		case "batch":
			v = batch
			n = 11000
		case "text", "stream":
			v = charEntry{Text: tc.s}
		}
		for _, impl := range []string{"std", "v1", "strict", "replace"} {
			name := tc.name + "/" + impl
			bad := tc.invalid && impl == "strict"
			if bad {
				name = "error/" + name
			}
			b.Run(name, func(b *testing.B) {
				var opts []xml.Options
				if impl == "replace" {
					opts = []xml.Options{xmltext.ReplaceInvalidCharacters(true)}
				}
				var run func() error
				switch impl {
				case "std":
					run = func() error { _, err := std.Marshal(v); return err }
				case "v1":
					run = func() error { _, err := v1.Marshal(v); return err }
				default:
					run = func() error { _, err := xml.Marshal(v, opts...); return err }
				}
				if tc.name == "stream" {
					switch impl {
					case "std":
						e := std.NewEncoder(io.Discard)
						run = func() error { return e.Encode(v) }
					case "v1":
						e := v1.NewEncoder(io.Discard)
						run = func() error { return e.Encode(v) }
					default:
						e := xmltext.NewEncoder(io.Discard, xmltext.AllowFragments(true))
						run = func() error {
							if err := xml.MarshalEncode(e, v, opts...); err != nil {
								return err
							}
							return e.Flush()
						}
					}
				}
				b.ReportAllocs()
				if !bad {
					b.SetBytes(int64(n))
				}
				for b.Loop() {
					if err := run(); (err != nil) != bad {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
