package email

import "testing"

func FuzzExtractPlainTextFromHTMLvsLegacy(f *testing.F) {
	f.Add("<p>Hello &amp; bye</p><script>x</script>")
	f.Add("<div title=\"<br>\">text</div>")
	f.Add("a < b &amp; c")
	f.Add("<script>a</script </p>")
	f.Fuzz(func(t *testing.T, input string) {
		if got, want := ExtractPlainTextFromHTML(input), extractPlainTextLegacy(input); got != want {
			t.Fatalf("divergence on %q:\n got: %q\nwant: %q", input, got, want)
		}
	})
}
