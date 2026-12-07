//go:build !darwin

package printing

// PrintHTML is not available here; callers fall back to window.print().
func PrintHTML(html, title string) error {
	if html == "" {
		return ErrEmpty
	}
	return ErrUnsupported
}
