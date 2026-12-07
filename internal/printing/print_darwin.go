//go:build darwin

package printing

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=11.0
#cgo LDFLAGS: -framework Cocoa -framework WebKit -framework PDFKit

#include <stdlib.h>

// Implemented in print_darwin.m
void plPrintHTML(const char *html, const char *title);
int plPrintHTMLToPDF(const char *html, const char *title, const char *path, double timeoutSeconds);
char *plPDFText(const char *path);
*/
import "C"

import (
	"errors"
	"unsafe"
)

// PrintHTML shows the macOS print dialog for html over the app's window. It
// returns once the job is queued on the main thread; the dialog runs there.
func PrintHTML(html, title string) error {
	if html == "" {
		return ErrEmpty
	}
	cHTML, cTitle := C.CString(html), C.CString(title)
	defer C.free(unsafe.Pointer(cHTML))
	defer C.free(unsafe.Pointer(cTitle))
	C.plPrintHTML(cHTML, cTitle)
	return nil
}

// printToPDFForTest runs the same print path without a dialog, saving to a
// PDF. It must be called on the main thread.
func printToPDFForTest(html, title, path string) error {
	cHTML, cTitle, cPath := C.CString(html), C.CString(title), C.CString(path)
	defer C.free(unsafe.Pointer(cHTML))
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cPath))
	switch C.plPrintHTMLToPDF(cHTML, cTitle, cPath, 20) {
	case 0:
		return nil
	case 1:
		return errors.New("print to PDF timed out")
	default:
		return errors.New("print to PDF failed")
	}
}

func pdfTextForTest(path string) string {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	text := C.plPDFText(cPath)
	if text == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(text))
	return C.GoString(text)
}
