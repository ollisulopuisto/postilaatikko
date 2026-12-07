//go:build darwin

package printing

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// AppKit and WebKit must run on the main thread. Go runs each test on its own
// goroutine, so the PDF is produced in TestMain (the main thread) and checked
// in the test.
func init() { runtime.LockOSThread() }

var pdfText string
var pdfErr error

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "print-test")
	if err != nil {
		panic(err)
	}
	pdf := filepath.Join(dir, "out.pdf")
	pdfErr = printToPDFForTest(`<!DOCTYPE html><html><head><meta charset="utf-8"></head><body><h1>Batch</h1><p>Oliko, millaista siis tarkoitit?</p></body></html>`, "Batch", pdf)
	if pdfErr == nil {
		pdfText = pdfTextForTest(pdf)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// 2026-12-07: the viewer's print button did nothing. WKWebView ignores
// window.print(); printing now goes through AppKit with an offscreen web view.
func TestPrintRendersTheMessageIntoAPrintJob(t *testing.T) {
	if pdfErr != nil {
		t.Fatal(pdfErr)
	}
	if !strings.Contains(pdfText, "Oliko, millaista siis tarkoitit?") || !strings.Contains(pdfText, "Batch") {
		t.Fatalf("printed text = %q", pdfText)
	}
}

func TestPrintRejectsAnEmptyDocument(t *testing.T) {
	if err := PrintHTML("", "x"); err == nil {
		t.Fatal("empty document accepted")
	}
}
