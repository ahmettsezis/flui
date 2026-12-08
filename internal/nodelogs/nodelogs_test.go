package nodelogs

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ahmettsezis/flui/internal/nodes"
	"github.com/ahmettsezis/flui/internal/store"
)

func TestParse(t *testing.T) {
	now := time.Date(2026, 12, 8, 13, 0, 0, 0, time.UTC)
	body := `[{"level":"warn","time":"2026-12-08 12:59:58 +0000","message":"[out_es] failed to flush the buffer. retry_times=1","retry_times":1},
	{"level":"info","message":"starting"},{"level":"error","message":"  "},{"tag":"fluent.error","time":1796734799.5,"message":"boom"}]
	{"level":"FATAL","time":"2999-01-01 00:00:00 +0000","message":"[bad id] x"}`
	got, err := Parse(strings.NewReader(body), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d entries: %+v", len(got), got)
	}
	if e := got[0]; e.Level != "warn" || e.PluginID != "out_es" || !e.TS.Equal(now.Add(-2*time.Second)) {
		t.Errorf("warn entry = %+v", e)
	}
	if e := got[1]; e.Level != "error" || e.Message != "boom" || e.TS.UnixMilli() != 1796734799500 {
		t.Errorf("tag entry = %+v", e)
	}
	if e := got[2]; e.Level != "fatal" || e.PluginID != "" || !e.TS.Equal(now) {
		t.Errorf("future entry = %+v", e)
	}

	if _, err := Parse(strings.NewReader(`"text"`), now); !errors.Is(err, ErrBadInput) {
		t.Errorf("string body: %v", err)
	}
	if _, err := Parse(strings.NewReader(`{"level":`), now); err == nil {
		t.Error("truncated body accepted")
	}
	many := "[" + strings.Repeat(`{"level":"warn","message":"x"},`, MaxBatch) + `{"level":"warn","message":"x"}]`
	if _, err := Parse(strings.NewReader(many), now); !errors.Is(err, ErrTooMany) {
		t.Errorf("oversized batch: %v", err)
	}
	long, _ := Parse(strings.NewReader(`{"level":"warn","message":"`+strings.Repeat("ç", maxMessageBytes)+`"}`), now)
	if len(long) != 1 || len(long[0].Message) > maxMessageBytes+len("…") || !strings.HasSuffix(long[0].Message, "…") {
		t.Errorf("long message not truncated: %d bytes", len(long[0].Message))
	}
}

func TestStore(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	n, err := nodes.NewRepo(st.DB).Create(ctx, nodes.Input{Name: "web-1", MonitorURL: "10.0.0.21"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	batch := make([]Entry, MaxPerNode)
	for i := range batch {
		batch[i] = Entry{TS: now, Level: "warn", Message: "old"}
	}
	if err := Insert(ctx, st.DB, n.ID, now.Add(-time.Hour), batch); err != nil {
		t.Fatal(err)
	}
	if err := Insert(ctx, st.DB, n.ID, now, []Entry{{TS: now, Level: "error", PluginID: "out_es", Message: "new"}}); err != nil {
		t.Fatal(err)
	}
	var count int
	_ = st.DB.QueryRow(`SELECT COUNT(*) FROM node_logs`).Scan(&count)
	if count != MaxPerNode {
		t.Errorf("kept %d lines, want %d", count, MaxPerNode)
	}

	got, err := List(ctx, st.DB, n.ID, 0, 2)
	if err != nil || len(got) != 2 || got[1].Message != "new" || got[1].PluginID != "out_es" || got[0].ID >= got[1].ID {
		t.Fatalf("list = %+v %v", got, err)
	}
	if after, _ := List(ctx, st.DB, n.ID, got[1].ID, 10); len(after) != 0 {
		t.Errorf("after newest = %+v", after)
	}

	if removed, err := Prune(ctx, st.DB, now.Add(-time.Minute)); err != nil || removed != MaxPerNode-1 {
		t.Errorf("prune removed %d, %v", removed, err)
	}
	if err := nodes.NewRepo(st.DB).Delete(ctx, n.ID); err != nil {
		t.Fatal(err)
	}
	_ = st.DB.QueryRow(`SELECT COUNT(*) FROM node_logs`).Scan(&count)
	if count != 0 {
		t.Errorf("lines left after node delete: %d", count)
	}
}
