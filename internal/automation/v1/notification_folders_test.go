package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type notificationOp struct {
	marked  []NotificationFolder
	setArgs []any
}

func (o *notificationOp) NotificationFolders(context.Context) ([]NotificationFolder, error) {
	return o.marked, nil
}

func (o *notificationOp) SetNotificationFolders(_ context.Context, account string, ids []string, notification bool) error {
	o.setArgs = []any{account, ids, notification}
	return nil
}

// Scope presets (#448): read needs mail.read, marking needs mail.write.
func TestNotificationFolderRoutes(t *testing.T) {
	for _, tc := range []struct {
		name, method, body string
		allow              bool
		wantCap            Capability
		want               int
	}{
		{"read", "GET", "", true, CapabilityMailRead, 200},
		{"read-denied", "GET", "", false, CapabilityMailRead, 403},
		{"mark", "POST", `{"accountId":"a","folderIds":["f"],"notification":true}`, true, CapabilityMailWrite, 200},
		{"mark-denied", "POST", `{"accountId":"a","folderIds":["f"],"notification":true}`, false, CapabilityMailWrite, 403},
		{"missing-flag", "POST", `{"accountId":"a","folderIds":["f"]}`, true, CapabilityMailWrite, 400},
		{"no-ids", "POST", `{"accountId":"a","folderIds":[],"notification":true}`, true, CapabilityMailWrite, 400},
		{"no-account", "POST", `{"folderIds":["f"],"notification":false}`, true, CapabilityMailWrite, 400},
		{"wrong-method", "DELETE", "", true, CapabilityMailRead, 405},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op := &notificationOp{marked: []NotificationFolder{{AccountID: "a", FolderID: "f"}}}
			mux := http.NewServeMux()
			MountNotificationFolderRoutes(mux, op, func(w http.ResponseWriter, r *http.Request, c Capability) bool {
				if tc.method != "DELETE" && c != tc.wantCap {
					t.Fatalf("capability %s, want %s", c, tc.wantCap)
				}
				if !tc.allow {
					http.Error(w, "forbidden", 403)
				}
				return tc.allow
			})
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(tc.method, "/v1/folders/notification", strings.NewReader(tc.body)))
			if w.Code != tc.want {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			if tc.name == "read" {
				var resp Response[[]NotificationFolder]
				if err := json.NewDecoder(w.Body).Decode(&resp); err != nil || len(resp.Data) != 1 || resp.Data[0].FolderID != "f" {
					t.Fatalf("read: %v %+v", err, resp)
				}
			}
			if tc.name == "mark" && (len(op.setArgs) != 3 || op.setArgs[0] != "a" || op.setArgs[2] != true) {
				t.Fatalf("mark args %v", op.setArgs)
			}
		})
	}
}
