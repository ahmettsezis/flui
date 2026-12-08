package collector

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ahmettsezis/flui/internal/config"
	"github.com/ahmettsezis/flui/internal/nodes"
	"github.com/ahmettsezis/flui/internal/store"
)

func setup(t *testing.T) (*sql.DB, *nodes.Repo, *Collector) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if _, err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	repo := nodes.NewRepo(st.DB)
	return st.DB, repo, New(st.DB, repo, config.Default().Collector, slog.New(slog.DiscardHandler))
}

// fakeFluentd serves the fixture with emit_records/write_count increased by step on every request.
func fakeFluentd(t *testing.T, step int64) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	fixture, err := os.ReadFile("testdata/plugins.json")
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/plugins.json" {
			http.NotFound(w, r)
			return
		}
		n := calls.Add(1) - 1
		body := strings.Replace(string(fixture), `"emit_records": 100`, fmt.Sprintf(`"emit_records": %d`, 100+n*step), 1)
		body = strings.Replace(body, `"write_count": 5`, fmt.Sprintf(`"write_count": %d`, 5+n), 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestFetchPluginsKeepsOutputsOnly(t *testing.T) {
	srv, _ := fakeFluentd(t, 0)
	ps, err := fetchPlugins(context.Background(), newHTTPClient(time.Second), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 || ps[0].PluginID != "out_es" || *ps[0].BufferTotalQueuedSize != 1024 || *ps[0].BufferAvailableRatio != 99.9 {
		t.Fatalf("plugins = %+v", ps)
	}
	if ps[1].BufferQueueLength != nil {
		t.Error("absent value should be nil")
	}
}

func TestFetchErrors(t *testing.T) {
	redirect := httptest.NewServer(http.RedirectHandler("http://169.254.169.254/", http.StatusFound))
	defer redirect.Close()
	garbage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) }))
	defer garbage.Close()
	c := newHTTPClient(time.Second)
	for name, u := range map[string]string{"redirect": redirect.URL, "garbage": garbage.URL, "refused": "http://127.0.0.1:1"} {
		if _, err := fetchPlugins(context.Background(), c, u); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestCollectStatusAndSeries(t *testing.T) {
	db, repo, c := setup(t)
	ctx := context.Background()
	srv, _ := fakeFluentd(t, 50)
	n, err := repo.Create(ctx, nodes.Input{Name: "web-1", MonitorURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if s := c.Status(n.ID); s.State != StatePending {
		t.Fatalf("initial state = %s", s.State)
	}

	start := time.Unix(1_800_000_000, 0)
	for i := range 3 {
		c.now = func() time.Time { return start.Add(time.Duration(i*10) * time.Second) }
		if err := c.CollectOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	s := c.Status(n.ID)
	if s.State != StateUp || s.Summary == nil || s.Summary.Plugins != 2 || s.Summary.BufferBytes != 1024 || s.Summary.RetryCount != 3 {
		t.Fatalf("status = %+v summary = %+v", s, s.Summary)
	}
	if s.Summary.EmitRecordsRate == nil || *s.Summary.EmitRecordsRate != 5 {
		t.Errorf("emit rate = %v, want 5/s", s.Summary.EmitRecordsRate)
	}

	series, err := Series(ctx, db, n.ID, start, start.Add(time.Minute), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(series) != 2 {
		t.Fatalf("series = %d", len(series))
	}
	es := series[1]
	if es.PluginID != "out_es" || len(es.TS) != 3 || es.EmitRecordsRate[0] != nil || *es.EmitRecordsRate[2] != 5 || *es.WriteRate[1] != 0.1 {
		t.Fatalf("out_es series = %+v", es)
	}

	c.now = func() time.Time { return start.Add(time.Minute) }
	srv.Close()
	if err := c.CollectOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if s := c.Status(n.ID); s.State != StateDown || s.LastError == "" || s.LastSeen == nil {
		t.Fatalf("after outage: %+v", s)
	}

	deleted, err := Prune(ctx, db, start.Add(15*time.Second))
	if err != nil || deleted != 4 {
		t.Errorf("prune deleted %d, %v", deleted, err)
	}
}

func TestStaleState(t *testing.T) {
	_, repo, c := setup(t)
	ctx := context.Background()
	srv, _ := fakeFluentd(t, 1)
	n, _ := repo.Create(ctx, nodes.Input{Name: "a", MonitorURL: srv.URL})
	now := time.Unix(1_800_000_000, 0)
	c.now = func() time.Time { return now }
	if err := c.CollectOnce(ctx); err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return now.Add(c.cfg.StaleAfter.D() + time.Second) }
	if s := c.Status(n.ID); s.State != StateStale {
		t.Fatalf("state = %s", s.State)
	}
}

func TestTest(t *testing.T) {
	_, _, c := setup(t)
	srv, _ := fakeFluentd(t, 1)
	count, err := c.Test(context.Background(), srv.URL)
	if err != nil || count != 2 {
		t.Fatalf("Test = %d, %v", count, err)
	}
}

func TestIndexThroughput(t *testing.T) {
	_, _, c := setup(t)
	now := time.Unix(1_800_000_000, 0)
	prev := now.Add(-10 * time.Second)
	c.now = func() time.Time { return now }

	pm := func(id string, emit float64) PluginMetrics {
		return PluginMetrics{PluginID: id, Type: "opensearch", EmitRecords: &emit}
	}
	snap := func(ts time.Time, ps ...PluginMetrics) *snapshot {
		s := &snapshot{ts: ts, plugins: map[string]PluginMetrics{}}
		for _, p := range ps {
			s.plugins[p.PluginID] = p
		}
		return s
	}

	c.states = map[int64]*nodeState{
		1: {
			lastSuccess: now,
			cur:         snap(now, pm("out_access", 1100), pm("out_errors", 120)),
			prev:        snap(prev, pm("out_access", 1000), pm("out_errors", 100)),
		},
		2: {
			lastSuccess: now,
			cur:         snap(now, pm("out_access", 3200), pm("out_audit", 50), pm("flui_logs", 20), pm("flui_logs_discard", 90)),
			prev:        snap(prev, pm("out_access", 3000), pm("flui_logs", 10), pm("flui_logs_discard", 10)),
		},
		3: {
			lastSuccess: now,
			lastErr:     "connection refused",
			cur:         snap(now, pm("out_access", 99900)),
			prev:        snap(prev, pm("out_access", 99000)),
		},
		4: {
			lastSuccess: now.Add(-31 * time.Second),
			cur:         snap(now.Add(-31*time.Second), pm("out_access", 99900)),
			prev:        snap(now.Add(-41*time.Second), pm("out_access", 99000)),
		},
		5: {
			lastSuccess: now,
			cur:         snap(now, pm("out_access", 10)),
			prev:        snap(prev, pm("out_access", 100)),
		},
		6: {
			lastSuccess: now,
			cur:         snap(now, pm("out_access", 100)),
		},
	}

	rows := c.IndexThroughput()
	if len(rows) != 3 {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[0].PluginID != "out_access" || rows[0].Type != "opensearch" || rows[0].Nodes != 4 || rows[0].RateNodes != 2 ||
		rows[0].EmitRecordsRate == nil || *rows[0].EmitRecordsRate != 30 {
		t.Errorf("out_access row = %+v", rows[0])
	}
	if rows[1].PluginID != "out_errors" || rows[1].Nodes != 1 || rows[1].RateNodes != 1 ||
		rows[1].EmitRecordsRate == nil || *rows[1].EmitRecordsRate != 2 {
		t.Errorf("out_errors row = %+v", rows[1])
	}
	if rows[2].PluginID != "out_audit" || rows[2].Nodes != 1 || rows[2].RateNodes != 0 || rows[2].EmitRecordsRate != nil {
		t.Errorf("out_audit row = %+v", rows[2])
	}
}
