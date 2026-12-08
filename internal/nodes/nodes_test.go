package nodes

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ahmettsezis/flui/internal/store"
)

func TestNormalizeMonitorURL(t *testing.T) {
	ok := map[string]string{
		"http://10.0.0.21:24220":     "http://10.0.0.21:24220",
		"10.0.0.21":                  "http://10.0.0.21:24220",
		" fluentd-01.lan:24230/ ":    "http://fluentd-01.lan:24230",
		"https://[fd00::1]:24220":    "https://[fd00::1]:24220",
		"HTTP://Fluentd.Example.com": "http://Fluentd.Example.com:24220",
	}
	for in, want := range ok {
		got, err := NormalizeMonitorURL(in)
		if err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "ftp://x", "http://user:pw@x:1", "http://x:1/api", "http://x:1?a=b", "http://x:99999", "file:///etc/passwd", "http://:24220"} {
		if _, err := NormalizeMonitorURL(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestSnippet(t *testing.T) {
	n := Node{Name: "web-1", MonitorURL: "http://10.0.0.21:24220"}
	s := Snippet(n, "", "")
	for _, want := range []string{"bind 10.0.0.21", "port 24220", "include_config false", "TCP 24220"} {
		if !strings.Contains(s, want) {
			t.Errorf("snippet missing %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "@FLUENT_LOG") {
		t.Error("log forwarding without token")
	}
	s = Snippet(n, "https://flui.lan:8443/api/v1/ingest/logs", "flui_log_abc")
	for _, want := range []string{"<label @FLUENT_LOG>", "@id flui_logs", "pattern /^\\[flui_logs\\]/",
		"endpoint https://flui.lan:8443/api/v1/ingest/logs", `"Authorization":"Bearer flui_log_abc"`, "fluent.{warn,error,fatal}"} {
		if !strings.Contains(s, want) {
			t.Errorf("log snippet missing %q:\n%s", want, s)
		}
	}
}

func TestLogToken(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	r := NewRepo(st.DB)
	n, err := r.Create(ctx, Input{Name: "web-1", MonitorURL: "10.0.0.21"})
	if err != nil || n.LogsEnabled {
		t.Fatalf("create: %+v %v", n, err)
	}
	first, err := r.RotateLogToken(ctx, n.ID)
	if err != nil || !strings.HasPrefix(first, "flui_log_") {
		t.Fatalf("rotate: %q %v", first, err)
	}
	if got, err := r.ByLogToken(ctx, first); err != nil || got.ID != n.ID || !got.LogsEnabled {
		t.Fatalf("lookup: %+v %v", got, err)
	}
	second, _ := r.RotateLogToken(ctx, n.ID)
	if _, err := r.ByLogToken(ctx, first); !errors.Is(err, ErrNotFound) {
		t.Errorf("old token still valid: %v", err)
	}
	if _, err := r.ByLogToken(ctx, second); err != nil {
		t.Errorf("new token: %v", err)
	}
	for _, bad := range []string{"", "x", "flui_log_", second + "x"} {
		if _, err := r.ByLogToken(ctx, bad); !errors.Is(err, ErrNotFound) {
			t.Errorf("token %q accepted", bad)
		}
	}
	if _, err := r.RotateLogToken(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("rotate missing: %v", err)
	}
}

func TestRepoCRUD(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	r := NewRepo(st.DB)

	n, err := r.Create(ctx, Input{Name: "web-1", MonitorURL: "10.0.0.21"})
	if err != nil || n.ID == 0 || n.MonitorURL != "http://10.0.0.21:24220" {
		t.Fatalf("create: %+v %v", n, err)
	}
	if _, err := r.Create(ctx, Input{Name: "WEB-1", MonitorURL: "10.0.0.22"}); !errors.Is(err, ErrDuplicate) {
		t.Errorf("duplicate: %v", err)
	}
	var verr *ValidationError
	if _, err := r.Create(ctx, Input{Name: "<script>", MonitorURL: "10.0.0.22"}); !errors.As(err, &verr) || verr.Field != "name" {
		t.Errorf("invalid name: %v", err)
	}
	n, err = r.Update(ctx, n.ID, Input{Name: "web-01", MonitorURL: "http://10.0.0.21:24230"})
	if err != nil || n.Name != "web-01" || n.MonitorURL != "http://10.0.0.21:24230" {
		t.Fatalf("update: %+v %v", n, err)
	}
	if _, err := r.Update(ctx, 999, Input{Name: "x", MonitorURL: "x"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("update missing: %v", err)
	}
	list, err := r.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %v", list, err)
	}
	if err := r.Delete(ctx, n.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Get(ctx, n.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("get deleted: %v", err)
	}
}
