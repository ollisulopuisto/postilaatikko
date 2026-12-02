package textrepair

import "testing"

func TestFinnishMojibakeRepairIsConservative(t *testing.T) {
	for _, test := range []struct{ in, want string }{
		{"HyvÃ¤ pÃ¤ivÃ¤, nÃ¤hdÃ¤Ã¤n myÃ¶hemmin!", "Hyvä päivä, nähdään myöhemmin!"},
		{"Hyvä päivä, nähdään myöhemmin!", "Hyvä päivä, nähdään myöhemmin!"},
		{"A single example Ã¤ is quoted here.", "A single example Ã¤ is quoted here."},
		{"Français déjà vu", "Français déjà vu"},
	} {
		if got := FinnishUTF8(test.in); got != test.want {
			t.Fatalf("%q => %q want %q", test.in, got, test.want)
		}
	}
}

func TestFinnishMojibakeRepairsMixedText(t *testing.T) {
	// A reply chain: the new part is mojibake, the quoted part was really
	// Latin-1 and already shows correct characters. Only the first changes.
	in := "Kiitos pientÃ¤ ja hyvÃ¤Ã¤ p\u00e4iv\u00e4\u00e4.\n> Terve, t\u00e4m\u00e4 on oikein."
	want := "Kiitos pient\u00e4 ja hyv\u00e4\u00e4 p\u00e4iv\u00e4\u00e4.\n> Terve, t\u00e4m\u00e4 on oikein."
	if got := FinnishUTF8(in); got != want {
		t.Fatalf("%q => %q want %q", in, got, want)
	}
}

func TestFinnishMojibakeRepairsHTMLAndPunctuation(t *testing.T) {
	in := "<p>pientÃ¤ lÃ¶ytyi â€“ hyvÃ¤</p>"
	want := "<p>pient\u00e4 l\u00f6ytyi \u2013 hyv\u00e4</p>"
	if got := FinnishUTF8(in); got != want {
		t.Fatalf("%q => %q want %q", in, got, want)
	}
}

func TestFinnishMojibakeKeepsLoneLatin1Lookalike(t *testing.T) {
	in := "Ã followed by plain text and a lone Ã¤ example"
	if got := FinnishUTF8(in); got != in {
		t.Fatalf("changed: %q", got)
	}
}
