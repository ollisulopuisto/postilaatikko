package imap

import "testing"

func TestHostRequiresIMAPID(t *testing.T) {
	for _, host := range []string{
		"imap.163.com", "imap.126.com", "imap.yeah.net", "imap.188.com",
		"imap.139.com", "IMAP.163.COM", " 163.com ",
	} {
		if !hostRequiresIMAPID(host) {
			t.Errorf("hostRequiresIMAPID(%q) = false, want true", host)
		}
	}
	for _, host := range []string{
		"imap.gmail.com", "imap.mailfence.com", "163.com.evil.example",
		"not163.com", "", "localhost",
	} {
		if hostRequiresIMAPID(host) {
			t.Errorf("hostRequiresIMAPID(%q) = true, want false", host)
		}
	}
}
