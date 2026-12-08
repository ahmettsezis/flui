// Package nodelogs stores the warn, error and fatal log lines that Fluentd nodes forward to flui.
package nodelogs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// MaxBatch is the maximum number of records accepted in one ingest request.
	MaxBatch = 2000
	// MaxPerNode is the number of most recent lines kept per node.
	MaxPerNode = 5000

	maxMessageBytes  = 4096
	maxPluginIDBytes = 128
	maxClockSkew     = time.Hour
)

var (
	Levels      = []string{"warn", "error", "fatal"}
	ErrTooMany  = errors.New("too many records in one request")
	ErrBadInput = errors.New("body must be JSON objects or arrays of objects")
)

type Entry struct {
	ID       int64     `json:"id"`
	TS       time.Time `json:"ts"`
	Level    string    `json:"level"`
	PluginID string    `json:"plugin_id,omitempty"`
	Message  string    `json:"message"`
}

// record is one Fluentd log event as sent by out_http with the flui snippet.
type record struct {
	Level   string          `json:"level"`
	Tag     string          `json:"tag"`
	Message string          `json:"message"`
	Time    json.RawMessage `json:"time"`
}

// Parse reads JSON objects, arrays of objects or newline-delimited JSON. Records with another level
// than warn, error or fatal, or without a message, are skipped.
func Parse(r io.Reader, now time.Time) ([]Entry, error) {
	dec := json.NewDecoder(r)
	var out []Entry
	add := func(rec record) error {
		if e, ok := rec.entry(now); ok {
			if len(out) == MaxBatch {
				return ErrTooMany
			}
			out = append(out, e)
		}
		return nil
	}
	for {
		var raw json.RawMessage
		if err := dec.Decode(&raw); errors.Is(err, io.EOF) {
			return out, nil
		} else if err != nil {
			return nil, err
		}
		var recs []record
		if len(raw) > 0 && raw[0] == '[' {
			if err := json.Unmarshal(raw, &recs); err != nil {
				return nil, ErrBadInput
			}
		} else {
			var rec record
			if err := json.Unmarshal(raw, &rec); err != nil {
				return nil, ErrBadInput
			}
			recs = []record{rec}
		}
		for _, rec := range recs {
			if err := add(rec); err != nil {
				return nil, err
			}
		}
	}
}

func (rec record) entry(now time.Time) (Entry, bool) {
	level := strings.ToLower(rec.Level)
	if level == "" {
		level = strings.TrimPrefix(rec.Tag, "fluent.")
	}
	msg := strings.TrimSpace(strings.ToValidUTF8(rec.Message, "\uFFFD"))
	if !slices.Contains(Levels, level) || msg == "" {
		return Entry{}, false
	}
	e := Entry{TS: parseTime(rec.Time, now), Level: level, Message: truncate(msg, maxMessageBytes)}
	if rest, ok := strings.CutPrefix(msg, "["); ok {
		if id, _, ok := strings.Cut(rest, "] "); ok && id != "" && !strings.ContainsAny(id, " \n") {
			e.PluginID = truncate(id, maxPluginIDBytes)
		}
	}
	return e, true
}

// parseTime accepts Fluentd's "2006-01-02 15:04:05 -0700" placeholder format, RFC 3339 and Unix seconds.
// Missing, invalid or implausible times fall back to the receive time.
func parseTime(raw json.RawMessage, now time.Time) time.Time {
	var t time.Time
	var s string
	if json.Unmarshal(raw, &s) == nil {
		for _, layout := range []string{"2006-01-02 15:04:05 -0700", time.RFC3339Nano} {
			if v, err := time.Parse(layout, s); err == nil {
				t = v
				break
			}
		}
	} else if f, err := strconv.ParseFloat(string(raw), 64); err == nil && f > 0 {
		t = time.Unix(0, int64(f*float64(time.Second)))
	}
	if t.IsZero() || t.After(now.Add(maxClockSkew)) {
		return now
	}
	return t
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s + "…"
}

// Insert stores entries for a node and drops lines beyond MaxPerNode.
func Insert(ctx context.Context, db *sql.DB, nodeID int64, received time.Time, entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO node_logs (node_id, ts, received_at, level, plugin_id, message)
		VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer func() { _ = stmt.Close() }()
	for _, e := range entries {
		if _, err := stmt.ExecContext(ctx, nodeID, e.TS.UnixMilli(), received.Unix(), e.Level, e.PluginID, e.Message); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM node_logs WHERE node_id = ? AND id <=
		(SELECT id FROM node_logs WHERE node_id = ? ORDER BY id DESC LIMIT 1 OFFSET ?)`, nodeID, nodeID, MaxPerNode); err != nil {
		return err
	}
	return tx.Commit()
}

// List returns up to limit of the newest lines of a node with an ID greater than after, oldest first.
func List(ctx context.Context, db *sql.DB, nodeID, after int64, limit int) ([]Entry, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, ts, level, plugin_id, message FROM node_logs
		WHERE node_id = ? AND id > ? ORDER BY id DESC LIMIT ?`, nodeID, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		var ts int64
		if err := rows.Scan(&e.ID, &ts, &e.Level, &e.PluginID, &e.Message); err != nil {
			return nil, err
		}
		e.TS = time.UnixMilli(ts).UTC()
		out = append(out, e)
	}
	slices.Reverse(out)
	return out, rows.Err()
}

// Prune deletes lines received before before.
func Prune(ctx context.Context, db *sql.DB, before time.Time) (int64, error) {
	res, err := db.ExecContext(ctx, `DELETE FROM node_logs WHERE received_at < ?`, before.Unix())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
