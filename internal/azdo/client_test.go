package azdo

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"azdo-tui/internal/config"
)

func TestListWorkItemsByWiql(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/_apis/wit/wiql"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"workItems":[{"id":1,"url":"` + serverURLPlaceholder(server.URL, r.URL.Path) + `"}]}`))
			return
		case strings.Contains(r.URL.Path, "/_apis/wit/workitemsbatch"):
			w.Header().Set("Content-Type", "application/json")
			body := `{"value":[{"id":1,"fields":{"System.Title":"Sample","System.State":"New","System.WorkItemType":"Task","System.AssignedTo":{"displayName":"Dana","uniqueName":"dana@example.com"},"System.IterationPath":"Proj\\Sprint 1","System.Description":"Desc"},"relations":[]}]}`
			_, _ = w.Write([]byte(body))
			return
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	cfg := config.Config{
		OrganizationURL: server.URL,
		Project:         "proj",
		PAT:             "token",
	}
	client := NewClient(cfg)
	client.httpClient = server.Client()

	items, err := client.ListWorkItemsByWiql("Select [System.Id] From WorkItems")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 work item, got %d", len(items))
	}
	got := items[0]
	if got.ID != 1 || got.Fields.Title != "Sample" || got.Fields.State != "New" {
		t.Fatalf("unexpected work item: %+v", got)
	}
}

func serverURLPlaceholder(base, path string) string {
	return strings.TrimSuffix(base, "/") + path
}
