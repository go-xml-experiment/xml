package standalone_test

import (
	"fmt"
	"io"
	"strings"

	xml "github.com/go-xml-experiment/xml"
	"github.com/go-xml-experiment/xml/xmltext"
)

func Example_rootPackage() {
	type Message struct {
		XMLName struct{} `xml:"message"`
		Text    string   `xml:",chardata"`
	}
	var message Message
	if err := xml.Unmarshal([]byte(`<message>hello</message>`), &message); err != nil {
		panic(err)
	}
	fmt.Println(message.Text)
	// Output: hello
}

func Example_xmltextStream() {
	d := xmltext.NewDecoder(strings.NewReader(`<greeting>안녕하세요</greeting>`))
	for {
		tok, err := d.ReadToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			panic(err)
		}
		if tok.Kind() == xmltext.Text {
			fmt.Println(string(tok.Text()))
		}
	}
	// Output: 안녕하세요
}
