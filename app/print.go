package app

import "github.com/ollisulopuisto/postilaatikko/internal/printing"

// printHTML is a variable so tests can observe calls without a print dialog.
var printHTML = printing.PrintHTML

// PrintHTML prints a document natively (macOS: the system print dialog).
// WKWebView ignores window.print(), so the viewer's print button needs this.
// Elsewhere it returns printing.ErrUnsupported and the viewer falls back to
// window.print().
func (a *App) PrintHTML(html, title string) error {
	return printHTML(html, title)
}
