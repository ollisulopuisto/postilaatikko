package gmail

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestFilesNamesAttachmentsWithoutContent(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		fields := r.URL.Query().Get("fields")
		if strings.Contains(fields, "data") || strings.Contains(fields, "snippet") || !strings.Contains(fields, "body/size") {
			t.Errorf("fields = %q: content must not be asked for", fields)
		}
		if r.URL.Path == "/messages/gone" {
			writeAPIError(w, http.StatusNotFound, "notFound", "gone")
			return
		}
		_, _ = w.Write([]byte(`{"id":"m1","payload":{"filename":"","mimeType":"multipart/mixed","parts":[
			{"filename":"","mimeType":"multipart/related","parts":[
				{"filename":"","mimeType":"text/html","body":{"size":9}},
				{"filename":"logo.png","mimeType":"image/png","headers":[{"name":"Content-Disposition","value":"inline; filename=logo.png"},{"name":"Content-ID","value":"<x>"}],"body":{"size":3}},
				{"filename":"photo.jpg","mimeType":"image/jpeg","headers":[{"name":"Content-Disposition","value":"inline"}],"body":{"size":4}}]},
			{"filename":"offer.pdf","mimeType":"application/pdf","headers":[{"name":"Content-Disposition","value":"attachment"},{"name":"Content-ID","value":"<y>"}],"body":{"size":240}}]}}`))
	})
	got, err := c.Files(context.Background(), []string{"gone", "m1"})
	if err != nil || len(got) != 1 || got[0].ID != "m1" {
		t.Fatalf("%+v %v", got, err)
	}
	if f := got[0].Files; len(f) != 2 || f[0].Name != "photo.jpg" || f[1] != (File{Name: "offer.pdf", ContentType: "application/pdf", Size: 240}) {
		t.Fatalf("files = %+v", got[0].Files)
	}
}
