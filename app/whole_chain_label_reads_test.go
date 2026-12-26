package app

import (
	"slices"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/virtualfolder"
)

func subjects[T any](of func(T) string, list []T) []string {
	found := []string{}
	for _, item := range list {
		found = append(found, of(item))
	}
	return found
}

func subjectOf(c *message.Conversation) string { return c.Subject }

// A mail that is also in the inbox belongs to its label's folder in every way
// that the app reads the folder, though the mail's one row is in the inbox.
func TestEveryReadOfALabelFolder(t *testing.T) {
	c := startWholeChain(t, "Gmail", map[string][]string{"Work": {"plan"}, "INBOX": {"one", "two", "three"}, "Trash": {"old"}})
	g := c.mailServer.(*memoryGmail)
	g.label("one", "Label_1", "")
	g.label("three", "Label_1", "UNREAD")
	g.label("three", "STARRED", "")
	c.do("folders", c.SyncFolders("acc"))
	c.do("sync", c.SyncFolder("acc", c.folder("INBOX")))
	c.both("the first sync", "INBOX", "one*", "three!", "two*")
	c.both("the first sync", "Work", "one*", "plan*", "three!")
	work := c.folder("Work")

	for _, read := range []struct {
		order, filter string
		want          []string
	}{
		{"newest", "", []string{"three", "one", "plan"}},
		{"oldest", "", []string{"plan", "one", "three"}},
		{"newest", "unread", []string{"one", "plan"}},
		{"oldest", "unread", []string{"plan", "one"}},
		{"newest", "starred", []string{"three"}},
		{"oldest", "starred", []string{"three"}},
	} {
		list, err := c.GetConversations("acc", work, 0, 50, read.order, read.filter)
		c.do("list", err)
		if got := subjects(subjectOf, list); !slices.Equal(got, read.want) {
			t.Errorf("%s %s: %v, want %v", read.order, read.filter, got, read.want)
		}
		if n, err := c.GetConversationCount("acc", work, read.filter); err != nil || n != len(read.want) {
			t.Errorf("%s counts %d (%v), want %d", read.filter, n, err, len(read.want))
		}
	}

	found, err := c.SearchConversations("acc", work, "example", 0, 20, "")
	c.do("search", err)
	n, err := c.GetSearchCount("acc", work, "example", "")
	c.do("search count", err)
	got := subjects(func(r *message.ConversationSearchResult) string { return r.Subject }, found)
	if slices.Sort(got); !slices.Equal(got, []string{"one", "plan", "three"}) || n != 3 {
		t.Errorf("search in the folder found %v and counts %d", got, n)
	}

	for name, view := range map[string]struct {
		view virtualfolder.VirtualFolder
		want []string
	}{
		"the folder":           {virtualfolder.VirtualFolder{FolderMode: "include", FolderIDs: []string{work}}, []string{"one", "plan", "three"}},
		"unread in the folder": {virtualfolder.VirtualFolder{FolderMode: "include", FolderIDs: []string{work}, ReadStatus: "unread"}, []string{"one", "plan"}},
		"starred in it":        {virtualfolder.VirtualFolder{FolderMode: "include", FolderIDs: []string{work}, StarStatus: "starred"}, []string{"three"}},
		"a search in it":       {virtualfolder.VirtualFolder{FolderMode: "include", FolderIDs: []string{work}, SearchQuery: "one"}, []string{"one"}},
	} {
		view.view.Name = name
		c.do("create "+name, c.CreateVirtualFolder(&view.view))
		views, err := c.GetVirtualFolders()
		c.do("views", err)
		for _, v := range views {
			if v.Name != name {
				continue
			}
			page, err := c.SearchMail(MailSearchRequest{SessionID: name, VirtualFolderID: v.ID, Limit: 50})
			c.do("open "+name, err)
			lists := map[string][]string{"live": subjects(subjectOf, page.Conversations)}
			if v.SearchQuery == "" { // a view with a search has no stored first page
				stored, err := c.GetVirtualFolderCachedView(v.ID)
				c.do("the stored "+name, err)
				lists["stored"] = subjects(subjectOf, stored.Conversations)
			}
			for how, got := range lists {
				if slices.Sort(got); !slices.Equal(got, view.want) {
					t.Errorf("a %s view of %s: %v, want %v", how, name, got, view.want)
				}
			}
			if v.SearchQuery != "" {
				continue // its number does not know the search, see ROADMAP
			}
			unread, err := c.GetVirtualFolderUnreadCounts()
			c.do("counts", err)
			want := len(slices.DeleteFunc(slices.Clone(view.want), func(s string) bool { return s == "three" }))
			if unread[v.ID] != want {
				t.Errorf("a view of %s: %d unread, want %d", name, unread[v.ID], want)
			}
		}
	}

	folders, err := c.GetFolders("acc")
	c.do("folders", err)
	for _, f := range folders {
		if f.ID == work && f.UnreadCount != 2 {
			t.Errorf("%d beside the folder, want 2", f.UnreadCount)
		}
	}
}
