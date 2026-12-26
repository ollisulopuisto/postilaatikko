package message

import (
	"slices"
	"testing"
)

// Programs read a folder's mail with this. A Gmail mail is in every folder
// whose label it has, also when it is stored only once.
func TestListByFolderHasTheMailOfALabel(t *testing.T) {
	s, want := labelledMailbox(t, 23)
	for folder, want := range map[string][]string{"news": want, "folder-1": want, "starred": want[:1]} {
		var got []string
		for offset := 0; offset < 30; offset += 5 {
			page, err := s.ListByFolder(folder, offset, 5)
			if err != nil {
				t.Fatal(err)
			}
			for _, h := range page {
				got = append(got, h.ID)
				if h.FolderID != folder {
					t.Errorf("%s in %s says it is in %s", h.ID, folder, h.FolderID)
				}
			}
		}
		// Mail of the same second may come in any order, as long as it is steady.
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Errorf("%s has %v, want %v", folder, got, want)
		}
	}
}
