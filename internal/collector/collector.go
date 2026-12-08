// Package collector polls Fluentd monitor_agent endpoints and stores the samples.
package collector

import (
	"cmp"
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/ahmettsezis/flui/internal/config"
	"github.com/ahmettsezis/flui/internal/nodes"
)

const (
	StatePending = "pending"
	StateUp      = "up"
	StateDown    = "down"
	StateStale   = "stale"

	maxParallel = 16
)

type Status struct {
	State     string     `json:"state"`
	LastSeen  *time.Time `json:"last_seen,omitempty"`
	LastError string     `json:"last_error,omitempty"`
	Summary   *Summary   `json:"summary,omitempty"`
}

// Summary aggregates the latest sample of all output plugins of a node.
type Summary struct {
	Plugins           int      `json:"plugins"`
	BufferBytes       int64    `json:"buffer_bytes"`
	QueueLength       int64    `json:"queue_length"`
	RetryCount        int64    `json:"retry_count"`
	MinAvailableRatio *float64 `json:"min_available_ratio,omitempty"`
	EmitRecordsRate   *float64 `json:"emit_records_rate,omitempty"`
	WriteRate         *float64 `json:"write_rate,omitempty"`
}

// IndexThroughput is the current throughput of one output plugin ID across all up nodes.
// EmitRecordsRate is nil when no node has two comparable counter samples yet; missing node
// contributions are excluded rather than treated as zero.
type IndexThroughput struct {
	PluginID        string   `json:"plugin_id"`
	Type            string   `json:"type"`
	Nodes           int      `json:"nodes"`
	RateNodes       int      `json:"rate_nodes"`
	EmitRecordsRate *float64 `json:"emit_records_rate"`
}

type snapshot struct {
	ts      time.Time
	plugins map[string]PluginMetrics // key: plugin_id
}

type nodeState struct {
	lastAttempt time.Time
	lastSuccess time.Time
	lastErr     string
	cur, prev   *snapshot
}

type Collector struct {
	db      *sql.DB
	nodes   *nodes.Repo
	log     *slog.Logger
	cfg     config.Collector
	client  *http.Client
	now     func() time.Time
	trigger chan struct{}

	mu     sync.RWMutex
	states map[int64]*nodeState
}

func New(db *sql.DB, repo *nodes.Repo, cfg config.Collector, log *slog.Logger) *Collector {
	return &Collector{
		db: db, nodes: repo, log: log, cfg: cfg,
		client:  newHTTPClient(cfg.Timeout.D()),
		now:     time.Now,
		trigger: make(chan struct{}, 1),
		states:  map[int64]*nodeState{},
	}
}

// Run collects every cfg.Interval (and on Trigger) until ctx is cancelled.
func (c *Collector) Run(ctx context.Context) {
	t := time.NewTicker(c.cfg.Interval.D())
	defer t.Stop()
	for {
		if err := c.CollectOnce(ctx); err != nil && ctx.Err() == nil {
			c.log.Error("collection failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-c.trigger:
		}
	}
}

// Trigger requests an immediate collection, e.g. after a node was added.
func (c *Collector) Trigger() {
	select {
	case c.trigger <- struct{}{}:
	default:
	}
}

func (c *Collector) Forget(id int64) {
	c.mu.Lock()
	delete(c.states, id)
	c.mu.Unlock()
}

type result struct {
	node    nodes.Node
	ts      time.Time
	plugins []PluginMetrics
	err     error
}

func (c *Collector) CollectOnce(ctx context.Context) error {
	list, err := c.nodes.List(ctx)
	if err != nil {
		return err
	}
	results := make([]result, len(list))
	sem := make(chan struct{}, maxParallel)
	var wg sync.WaitGroup
	for i, n := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = result{node: n, ts: c.now()}
			if ps, err := fetchPlugins(ctx, c.client, n.MonitorURL); err != nil {
				results[i].err = err
			} else {
				results[i].plugins = ps
			}
		}()
	}
	wg.Wait()

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	for _, r := range results {
		if err := insertSamples(ctx, tx, r.node.ID, r.ts, r.plugins); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	for _, r := range results {
		if r.node.ID == 0 {
			continue
		}
		st := c.states[r.node.ID]
		if st == nil {
			st = &nodeState{}
			c.states[r.node.ID] = st
		}
		st.lastAttempt = r.ts
		if r.err != nil {
			if st.lastErr != r.err.Error() {
				c.log.Warn("node unreachable", "node", r.node.Name, "err", r.err)
			}
			st.lastErr = r.err.Error()
			continue
		}
		if st.lastErr != "" {
			c.log.Info("node reachable again", "node", r.node.Name)
		}
		st.lastErr, st.lastSuccess = "", r.ts
		snap := &snapshot{ts: r.ts, plugins: map[string]PluginMetrics{}}
		for _, p := range r.plugins {
			snap.plugins[p.PluginID] = p
		}
		st.prev, st.cur = st.cur, snap
	}
	return nil
}

// Test checks that a monitor_agent is reachable and returns the number of output plugins.
func (c *Collector) Test(ctx context.Context, monitorURL string) (int, error) {
	ps, err := fetchPlugins(ctx, c.client, monitorURL)
	if err != nil {
		return 0, err
	}
	return len(ps), nil
}

func (c *Collector) Status(id int64) Status {
	c.mu.RLock()
	defer c.mu.RUnlock()
	st := c.states[id]
	if st == nil {
		return Status{State: StatePending}
	}
	out := Status{LastError: st.lastErr}
	if !st.lastSuccess.IsZero() {
		ls := st.lastSuccess.UTC()
		out.LastSeen = &ls
	}
	switch {
	case st.lastErr != "":
		out.State = StateDown
	case c.now().Sub(st.lastSuccess) > c.cfg.StaleAfter.D():
		out.State = StateStale
	default:
		out.State = StateUp
	}
	if st.cur != nil {
		out.Summary = summarize(st.cur, st.prev)
	}
	return out
}

// IndexThroughput returns current output throughput grouped by plugin ID across every up node.
// Rows with a known rate sort first, highest first; unavailable rates sort last by ID.
func (c *Collector) IndexThroughput() []IndexThroughput {
	c.mu.RLock()
	defer c.mu.RUnlock()

	nodeIDs := make([]int64, 0, len(c.states))
	for id := range c.states {
		nodeIDs = append(nodeIDs, id)
	}
	slices.Sort(nodeIDs)

	type aggregate struct {
		typ       string
		nodes     int
		rateNodes int
		rate      float64
	}
	byID := map[string]*aggregate{}
	now := c.now()
	for _, nodeID := range nodeIDs {
		st := c.states[nodeID]
		if st.cur == nil || st.lastErr != "" || now.Sub(st.lastSuccess) > c.cfg.StaleAfter.D() {
			continue
		}
		var dt float64
		if st.prev != nil {
			dt = st.cur.ts.Sub(st.prev.ts).Seconds()
		}
		keys := make([]string, 0, len(st.cur.plugins))
		for key := range st.cur.plugins {
			if !nodes.IsLogForwarder(key) {
				keys = append(keys, key)
			}
		}
		slices.Sort(keys)
		for _, key := range keys {
			p := st.cur.plugins[key]
			a := byID[key]
			if a == nil {
				a = &aggregate{typ: p.Type}
				byID[key] = a
			}
			a.nodes++
			if st.prev == nil || dt <= 0 {
				continue
			}
			old, ok := st.prev.plugins[key]
			if !ok {
				continue
			}
			if d, ok := delta(p.EmitRecords, old.EmitRecords); ok {
				a.rate += d / dt
				a.rateNodes++
			}
		}
	}

	out := make([]IndexThroughput, 0, len(byID))
	for id, a := range byID {
		row := IndexThroughput{PluginID: id, Type: a.typ, Nodes: a.nodes, RateNodes: a.rateNodes}
		if a.rateNodes > 0 {
			rate := a.rate
			row.EmitRecordsRate = &rate
		}
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, b IndexThroughput) int {
		aMissing, bMissing := a.EmitRecordsRate == nil, b.EmitRecordsRate == nil
		if aMissing != bMissing {
			if aMissing {
				return 1
			}
			return -1
		}
		if !aMissing {
			if order := cmp.Compare(*b.EmitRecordsRate, *a.EmitRecordsRate); order != 0 {
				return order
			}
		}
		return cmp.Compare(a.PluginID, b.PluginID)
	})
	return out
}

func summarize(cur, prev *snapshot) *Summary {
	s := &Summary{Plugins: len(cur.plugins)}
	var emitRate, writeRate float64
	haveRate := false
	for key, p := range cur.plugins {
		s.BufferBytes += i64(p.BufferTotalQueuedSize)
		s.QueueLength += i64(p.BufferQueueLength)
		s.RetryCount += i64(p.RetryCount)
		if r := p.BufferAvailableRatio; r != nil && (s.MinAvailableRatio == nil || *r < *s.MinAvailableRatio) {
			v := *r
			s.MinAvailableRatio = &v
		}
		if prev == nil {
			continue
		}
		dt := cur.ts.Sub(prev.ts).Seconds()
		old, ok := prev.plugins[key]
		if !ok || dt <= 0 {
			continue
		}
		if d, ok := delta(p.EmitRecords, old.EmitRecords); ok {
			emitRate += d / dt
			haveRate = true
		}
		if d, ok := delta(p.WriteCount, old.WriteCount); ok {
			writeRate += d / dt
			haveRate = true
		}
	}
	if haveRate {
		s.EmitRecordsRate, s.WriteRate = &emitRate, &writeRate
	}
	return s
}

func delta(cur, prev *float64) (float64, bool) {
	if cur == nil || prev == nil || *cur < *prev {
		return 0, false
	}
	return *cur - *prev, true
}

func i64(v *float64) int64 {
	if v == nil {
		return 0
	}
	return int64(*v)
}
