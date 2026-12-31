// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package xml implements semantic processing of XML: it marshals Go values
// to XML and unmarshals XML into Go values. It is built on the syntactic
// layer in [github.com/go-xml-experiment/xml/xmltext], as encoding/json/v2 is built on
// encoding/json/jsontext.
//
// # Invalid characters
//
// Unlike encoding/xml, Marshal and MarshalWrite report malformed UTF-8 and
// characters outside the XML 1.0 Char production by default. To migrate
// display text such as filenames, log messages or external database values,
// pass xmltext.ReplaceInvalidCharacters(true). For example:
//
//	data, err := xml.Marshal(value, xmltext.ReplaceInvalidCharacters(true))
//
// This substitutes U+FFFD in ordinary attributes, element text and CDATA.
// It loses information. Distinct filenames can become identical, so avoid
// replacement for identity checks, signed XML and lossless round trips.
// Non-empty innerxml is rejected because it bypasses character and structure
// checks. Custom marshalers and registered functions using the encoder follow
// the same rules. MarshalEncode inherits the encoder setting unless overridden
// for that call. The option has no effect on unmarshaling.
//
// To read damaged input from an external producer, explicitly enable
// recovery on the decoder or pass it to Unmarshal or UnmarshalRead:
//
//	err := xml.Unmarshal(data, &value, xmltext.RecoverInvalidCharacters(true))
//
// Recovery replaces literal invalid characters in text, CDATA and ordinary
// quoted attributes. Invalid character references such as &#x1; still fail
// under the default reference rules. Namespace declarations are never
// repaired. Fields tagged innerxml retain the original, possibly invalid
// bytes. UnmarshalDecode inherits the decoder setting unless overridden
// for that call. Recovery has the same data loss risks as replacement.
//
// # Elements and text
//
// A Go value is marshaled either as an element or as text. Text is what
// an attribute value or the character data of a simple element holds:
// booleans, numbers, strings and byte slices (written verbatim), and any
// type with an AppendText, MarshalText or a text function registered with
// [MarshalFunc]. Every other type is marshaled as an element whose name is
// given by the context: the field tag of the enclosing struct, or for the
// top-level value its XMLName field or its type name.
//
// A struct is marshaled as an element holding its fields: attributes first,
// then character data, comments and child elements in field order. The
// struct tag grammar is that of encoding/xml, with omitzero added.
//
// Names match exactly, namespace included. A tag without a namespace names
// an element or attribute in no namespace, as in Namespaces in XML 1.0,
// and does not match the same local name in another namespace; elements of
// a parent>child chain are in no namespace. An XMLName tag with a name
// requires the element to have that name and namespace, and a field whose
// tag has no namespace takes the name of its type's XMLName tag, namespace
// included. If both tags specify a namespace, they must agree.
// (encoding/xml matches a name without a namespace in any namespace.)
//
// The flag qualified on an XMLName tag, as in `xml:"urn:n root,qualified"`,
// puts the element names without a namespace of that struct in the
// namespace of its element, like a JAXB package with elementFormDefault
// QUALIFIED: a field tagged "items" then names {urn:n}items, and so do the
// elements of a parent>child chain. Structs written as its children inherit
// this unless their own XMLName tag names a namespace. Marshal writes such
// an element in the default namespace when that is free, so that its
// children need no prefix. Attribute names are not affected.
//
// Unmarshal puts the namespace declarations of an element into its
// ",any,attr" field when that field is a slice of attributes, named as the
// Decoder names them (Space XMLNSNamespace), and Marshal writes them back,
// so the element keeps its prefixes and a prefix used only in an attribute
// value or text (xsi:type="p:T") stays declared. Without such a field the
// declarations are dropped and Marshal generates prefixes (ns1, ns2, ...).
//
// Byte slices and byte arrays hold text. Other slices and arrays marshal
// as one element per item, all with the same name. Unmarshal appends one
// item per element to a slice and rejects non-byte arrays.
// An ",any,attr" field must hold an attribute or a slice of attributes.
// An innerxml field must hold a string or byte slice, optionally through pointers.
// A nil pointer or interface is omitted.
//
// # Methods and functions
//
// A type controls its own representation through [MarshalerTo] and
// [UnmarshalerFrom], whose methods write and read the content of an element
// whose start tag the caller has already handled, or through the text
// methods. [WithMarshalers] and [WithUnmarshalers] override a type's
// representation for a single call.
package xml
