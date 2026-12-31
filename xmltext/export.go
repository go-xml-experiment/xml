// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xmltext

import (
	"bytes"

	"github.com/go-xml-experiment/xml/internal/xmlopts"
)

// Internal is for internal use only.
// This is exempt from the Go compatibility agreement.
var Internal exporter

type exporter struct{}

// Export exposes internal functionality of the "xmltext" package
// to encoding/xml, like jsontext.Internal does for encoding/json.
func (exporter) Export(p *xmlopts.NotForPublicUse) export {
	if p != &xmlopts.AllowInternalUse {
		panic("unauthorized call to Export")
	}
	return export{}
}

type export struct{}

// StringCache returns the string cache of d, which encoding/xml sets while
// it unmarshals and clears afterwards.
func (export) StringCache(d *Decoder) **[256]string { return &d.stringCache }

// EncoderState and DecoderState return a slot that the v2 package uses to
// find its options and state from an Encoder or Decoder passed to a
// MarshalerTo or UnmarshalerFrom method, as jsontext keeps json.Options
// in its coders. An Encoder keeps it across Reset, so that a pooled
// encoding/xml Encoder reuses its state; a Decoder's Reset clears it.
func (export) EncoderState(e *Encoder) *any { return &e.user }
func (export) DecoderState(d *Decoder) *any { return &d.user }

// OpenDepth returns the number of elements open after the last token
// returned by d: unlike StackDepth, an element whose end tag was just
// returned no longer counts.
func (export) OpenDepth(d *Decoder) int {
	if d.popEnd {
		return len(d.stack) - 1
	}
	return len(d.stack)
}

// BufferedEnd reports whether ReadToken can consume an end tag without
// refilling the input or overwriting the current text bytes.
func (export) BufferedEnd(d *Decoder) bool {
	if d.bi < d.bn {
		return d.bnd[d.bi].kind == EndElement
	}
	b := d.buf[d.pos:]
	return !d.partial && len(b) >= 4 && b[0] == '<' && b[1] == '/' && bytes.IndexByte(b[2:], '>') >= 0
}

// RawDecl reports, for a Decoder with RawNesting, whether the last start
// element it returned has a namespace declaration among its attributes.
func (export) RawDecl(d *Decoder) bool { return d.rawDecl }

// StartToken returns the start element token d returned last, which must
// be d's current token: encoding/xml reads its attributes later than
// ReadToken without keeping the Token.
func (export) StartToken(d *Decoder) Token { return Token{d: d, kind: StartElement} }

// PreferDefaultNamespace asks e to write the pending start tag, whose
// element has a namespace, in the default namespace when the element's
// namespace has no prefix in scope and no default namespace is in scope,
// instead of generating a prefix. the v2 package uses it for the elements
// of a qualified struct, whose unqualified children share their namespace,
// so that they need no xmlns="".
func (export) PreferDefaultNamespace(e *Encoder) {
	if e.inStart {
		e.tdefNS = true
	}
}

// PendingAttrs reports attributes not yet counted by OutputOffset.
func (export) PendingAttrs(e *Encoder) bool {
	return e.inStart && len(e.tattrs) != 0
}

// Capturing reports whether d has a capture active; see StartCapture.
func (export) Capturing(d *Decoder) bool { return d.capturing }

// SetReplaceInvalidCharacters scopes a MarshalEncode override to one call.
func (export) SetReplaceInvalidCharacters(e *Encoder, v bool) bool {
	old := e.replace
	e.replace = v
	return old
}

// SetRecoverInvalidCharacters scopes an UnmarshalDecode override to one call.
func (export) SetRecoverInvalidCharacters(d *Decoder, v bool) bool {
	old := d.opts.RecoverInvalidCharacters
	d.opts.RecoverInvalidCharacters = v
	return old
}

// Scope streaming limits to the current MarshalEncode or UnmarshalDecode call.
func (export) SetEncoderMaxDepth(e *Encoder, n int) int {
	old := e.maxDepth
	e.maxDepth = n
	return old
}

func (export) SetDecoderMaxDepth(d *Decoder, n int) int {
	old := d.opts.MaxDepth
	d.opts.MaxDepth = n
	return old
}

func (export) SetMaxAttributes(d *Decoder, n int) int {
	old := d.maxAttrs
	d.maxAttrs = attributeLimit(n)
	return old
}

// GuardEncoder and GuardDecoder confine a callback to its own element.
// A final depth check alone cannot detect a callback moving to a sibling.
func (export) GuardEncoder(e *Encoder) func() {
	old := e.guardAt
	e.guardAt = len(e.stack)
	return func() { e.guardAt = old }
}

func (export) GuardDecoder(d *Decoder) func() {
	old := d.guardAt
	d.guardAt = len(d.stack)
	return func() { d.guardAt = old }
}

func (export) Indent(e *Encoder) (string, string) { return e.ipre, e.iunit }

func (export) OverrideEntities(d *Decoder, o xmlopts.Options) func() {
	m, limit, unknown := d.opts.Entities, d.refMax, d.unknownOK
	if o.Set&xmlopts.HasEntities != 0 {
		d.setEntities(o.Entities)
	}
	if o.Set&xmlopts.HasAllowUnknownEntities != 0 {
		d.unknownOK = o.AllowUnknownEntit
	}
	return func() { d.opts.Entities, d.refMax, d.unknownOK = m, limit, unknown }
}
