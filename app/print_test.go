package app

import "testing"

func TestPrintHTMLPrintsNativelyAndIsAvailableToMailWindows(t *testing.T) {
	var gotHTML, gotTitle string
	previous := printHTML
	printHTML = func(html, title string) error { gotHTML, gotTitle = html, title; return nil }
	defer func() { printHTML = previous }()
	a := &App{}
	if err := a.PrintHTML("<p>x</p>", "Batch"); err != nil || gotHTML != "<p>x</p>" || gotTitle != "Batch" {
		t.Fatalf("PrintHTML = %v, %q, %q", err, gotHTML, gotTitle)
	}
	if _, ok := a.readerMethods()["PrintHTML"]; !ok {
		t.Fatal("mail and reader windows cannot print")
	}
}
