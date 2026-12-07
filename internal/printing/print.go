// Package printing prints an HTML document through the operating system.
//
// WKWebView on macOS ignores window.print(), so the viewer's print button did
// nothing there. On macOS the document is loaded into an offscreen web view
// and printed with the standard print dialog; elsewhere ErrUnsupported tells
// the caller to fall back to window.print().
package printing

import "errors"

// ErrUnsupported means this platform has no native print path.
var ErrUnsupported = errors.New("native printing is not supported on this platform")

// ErrEmpty means there was nothing to print.
var ErrEmpty = errors.New("nothing to print")
