// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xml_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/go-xml-experiment/xml"
	xmlv1 "github.com/go-xml-experiment/xml/v1"
)

func TestNestedInnerXML(t *testing.T) {
	type node struct {
		Inner []byte `xml:",innerxml"`
		C     []node `xml:",any"`
	}
	data := []byte(strings.Repeat("<n>", 512) + strings.Repeat("x", 64<<10) + strings.Repeat("</n>", 512))
	for name, decode := range map[string]func([]byte, any) error{
		"default": func(b []byte, v any) error { return xml.Unmarshal(b, v) },
		"v1":      xmlv1.Unmarshal,
	} {
		t.Run(name, func(t *testing.T) {
			var n, next node
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			if err := decode(data, &n); err != nil {
				t.Fatal(err)
			}
			runtime.ReadMemStats(&after)
			if got := after.TotalAlloc - before.TotalAlloc; got > 16<<20 {
				t.Errorf("allocated %d bytes", got)
			}
			child := &n.C[0]
			child.Inner = append(child.Inner, '!')
			if err := decode([]byte("<n>other</n>"), &next); err != nil {
				t.Fatal(err)
			}
			if string(n.Inner) != string(data[3:len(data)-4]) {
				t.Fatal("outer innerxml changed")
			}
		})
	}
}

func TestEmptyInnerXML(t *testing.T) {
	for _, in := range []string{"<a/>", "<a></a>"} {
		var n struct {
			Inner []byte `xml:",innerxml"`
		}
		if err := xml.Unmarshal([]byte(in), &n); err != nil {
			t.Fatal(err)
		}
		if n.Inner == nil || len(n.Inner) != 0 {
			t.Errorf("%s: got %#v, want non-nil empty innerxml", in, n.Inner)
		}
	}
}
