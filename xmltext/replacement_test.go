// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xmltext

import (
	"bytes"
	"fmt"
	"io"
	"testing"
)

func TestReplaceTokens(t *testing.T) {
	for _, tag := range []string{"x", "x xmlns=\"urn:test\""} {
		var buf bytes.Buffer
		e := NewEncoder(&buf, ReplaceInvalidCharacters(true))
		d := NewDecoderBytes([]byte("<" + tag + " a=\"ok\">ok<![CDATA[ok]]></x>"))
		for {
			tok, err := d.ReadToken()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			tok = tok.Clone()
			// A strict decoder cannot supply invalid data. Inject it into the owned copy.
			switch tok.Kind() {
			case Text, CData:
				tok.own.text = []byte{1, 255}
			case StartElement:
				for i, a := range tok.own.attrs {
					if a.Name.Local == "a" {
						tok.own.attrs[i].Value = "\x01\xff"
					}
				}
			}
			if err := e.WriteToken(tok); err != nil {
				t.Fatal(err)
			}
			if len(tok.own.text) > 0 && !bytes.Equal(tok.own.text, []byte{1, 255}) {
				t.Fatal("modified token")
			}
		}
		if err := e.Close(); err != nil || bytes.Count(buf.Bytes(), []byte("��")) != 3 {
			t.Fatalf("%s %v", buf.String(), err)
		}
	}
}

func TestReplaceCData(t *testing.T) {
	var b bytes.Buffer
	e := NewEncoder(&b, ReplaceInvalidCharacters(true))
	if err := e.BeginElement(Name{Local: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := e.CData([]byte("<&\x00]]>\xff")); err != nil {
		t.Fatal(err)
	}
	if err := e.EndElement(); err != nil {
		t.Fatal(err)
	}
	if err := e.Close(); err != nil || b.String() != "<x><![CDATA[<&�]]]]><![CDATA[>�]]></x>" {
		t.Fatalf("%q %v", b.String(), err)
	}
}

func TestReplaceStillStrict(t *testing.T) {
	for _, space := range []string{"", "urn:x"} {
		for name, write := range map[string]func(*Encoder) error{
			"element":   func(e *Encoder) error { return e.BeginElement(Name{Local: "a\x01"}) },
			"attr":      func(e *Encoder) error { return e.Attr(Name{Local: "a\xff"}, "") },
			"prefix":    func(e *Encoder) error { return e.Attr(Name{Space: XMLNSNamespace, Local: "a\x00"}, "uri") },
			"namespace": func(e *Encoder) error { return e.Attr(Name{Space: XMLNSNamespace, Local: "p"}, "uri\x01") },
			"generated": func(e *Encoder) error {
				if err := e.BeginElement(Name{Space: "uri\xff", Local: "a"}); err != nil {
					return err
				}
				return e.EndElement()
			},
			"duplicate": func(e *Encoder) error {
				a := Name{Local: "a"}
				if err := e.Attr(a, "1"); err != nil {
					t.Fatal(err)
				}
				if err := e.Attr(a, "2"); err != nil {
					return err
				}
				return e.EndElement()
			},
			"raw":         func(e *Encoder) error { return e.WriteRaw([]byte("&#1;")) },
			"comment":     func(e *Encoder) error { return e.Comment([]byte("--")) },
			"commentChar": func(e *Encoder) error { return e.Comment([]byte("\x01")) },
			"pi":          func(e *Encoder) error { return e.ProcInst("p", []byte("?>")) },
			"piChar":      func(e *Encoder) error { return e.ProcInst("p", []byte("\xff")) },
		} {
			e := NewEncoder(io.Discard, ReplaceInvalidCharacters(true))
			if err := e.BeginElement(Name{Space: space, Local: "x"}); err != nil {
				t.Fatal(err)
			}
			if write(e) == nil {
				t.Errorf("%q accepted %s", space, name)
			}
		}
	}
}

func ExampleReplaceInvalidCharacters() {
	var buf bytes.Buffer
	e := NewEncoder(&buf, ReplaceInvalidCharacters(true))
	if err := e.BeginElement(Name{Local: "log"}); err != nil {
		panic(err)
	}
	if err := e.Text("a\xff&b"); err != nil {
		panic(err)
	}
	if err := e.EndElement(); err != nil {
		panic(err)
	}
	if err := e.Close(); err != nil {
		panic(err)
	}
	fmt.Println(buf.String())
	// Output: <log>a�&amp;b</log>
}
