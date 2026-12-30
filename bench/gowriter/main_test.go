package main

import "testing"

func TestChecksumNamespaces(t *testing.T) {
	const start = `<r xmlns:p="urn:one" xmlns:q="urn:two">`
	sum := func(body string) int32 {
		t.Helper()
		_, got, err := checksum([]byte(start + body + "</r>"))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if sum("<p:a/>") == sum("<q:a/>") {
		t.Error("element namespace ignored")
	}
	if sum(`<a p:x="1"/>`) == sum(`<a q:x="1"/>`) {
		t.Error("attribute namespace ignored")
	}
}
