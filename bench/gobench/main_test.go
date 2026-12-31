package main

import (
	"bytes"
	"testing"

	"github.com/go-xml-experiment/xml/xmltext"
)

func TestStreamingText(t *testing.T) {
	data := append([]byte("<r>  a"), bytes.Repeat([]byte(" "), 17<<20)...)
	data = append(data, "&amp;한😀  </r>"...)
	got, err := consumeXMLTextReaderStream(data)
	if err != nil {
		t.Fatal(err)
	}
	want, err := consumeDecoder(xmltext.NewDecoderBytes(data, xmltext.MaxTokenSize(0)))
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
