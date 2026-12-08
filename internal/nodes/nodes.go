// Package nodes stores the Fluentd instances monitored by flui.
package nodes

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const defaultMonitorPort = 24220

var (
	ErrNotFound  = errors.New("node not found")
	ErrDuplicate = errors.New("a node with this name already exists")
	namePattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,63}$`)
)

type Node struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	MonitorURL string    `json:"monitor_url"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	// LogsEnabled reports whether a log forwarding token exists for the node.
	LogsEnabled bool `json:"logs_enabled"`
}

type Input struct {
	Name       string `json:"name"`
	MonitorURL string `json:"monitor_url"`
}

// ValidationError is returned for invalid user input; its message is safe to show.
type ValidationError struct{ Field, Msg string }

func (e *ValidationError) Error() string { return e.Field + ": " + e.Msg }

// Normalize validates the input and canonicalises the monitor URL to scheme://host:port.
func (in *Input) Normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	if !namePattern.MatchString(in.Name) {
		return &ValidationError{"name", "use 1-64 letters, digits, spaces, '.', '_' or '-'"}
	}
	u, err := NormalizeMonitorURL(in.MonitorURL)
	if err != nil {
		return err
	}
	in.MonitorURL = u
	return nil
}

func NormalizeMonitorURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	bad := &ValidationError{"monitor_url", "must look like http://10.0.0.21:24220"}
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", bad
	}
	port := defaultMonitorPort
	if p := u.Port(); p != "" {
		if port, err = strconv.Atoi(p); err != nil || port < 1 || port > 65535 {
			return "", bad
		}
	}
	return u.Scheme + "://" + net.JoinHostPort(u.Hostname(), strconv.Itoa(port)), nil
}

// LogOutputID is the @id of the Fluentd output that forwards logs to flui. Its own log lines are
// excluded from forwarding so that a failing flui endpoint cannot feed back into itself.
const (
	LogOutputID  = "flui_logs"
	logDiscardID = "flui_logs_discard"
)

// IsLogForwarder reports whether pluginID is one of the outputs added by the log forwarding snippet.
func IsLogForwarder(pluginID string) bool { return pluginID == LogOutputID || pluginID == logDiscardID }

// Snippet returns the Fluentd configuration that exposes metrics for this node. When logToken is set, it
// also forwards Fluentd's own warn, error and fatal log lines to logEndpoint.
func Snippet(n Node, logEndpoint, logToken string) string {
	u, _ := url.Parse(n.MonitorURL)
	bind := u.Hostname()
	s := fmt.Sprintf(`# flui: metrics for node %q
# Allow TCP %s only from the flui server. See docs/setup.md.
<source>
  @type monitor_agent
  bind %s
  port %s
  include_config false
</source>
`, n.Name, u.Port(), bind, u.Port())
	if logToken == "" {
		return s
	}
	return s + fmt.Sprintf(`
# flui: forward Fluentd's own warn/error/fatal logs. Keep the token secret.
# Copy flui's CA (<data_dir>/tls/ca.pem) to /etc/fluent/flui-ca.pem, or remove
# tls_ca_cert_path if flui uses a publicly trusted certificate.
# If the config already has <label @FLUENT_LOG>, merge these blocks into it.
<label @FLUENT_LOG>
  <filter fluent.**>
    @type grep
    <exclude>
      key message
      pattern /^\[%s\]/
    </exclude>
  </filter>
  <filter fluent.**>
    @type record_transformer
    <record>
      level ${tag_parts[1]}
      time ${time}
    </record>
  </filter>
  <match fluent.{warn,error,fatal}>
    @type http
    @id %s
    endpoint %s
    headers {"Authorization":"Bearer %s"}
    json_array true
    retryable_response_codes [429, 503]
    tls_ca_cert_path /etc/fluent/flui-ca.pem
    <format>
      @type json
    </format>
    <buffer>
      flush_interval 5s
      chunk_limit_size 512k
      total_limit_size 16m
      overflow_action drop_oldest_chunk
      retry_max_interval 60s
    </buffer>
  </match>
  <match fluent.**>
    @type null
    @id %s
  </match>
</label>
`, LogOutputID, LogOutputID, logEndpoint, logToken, logDiscardID)
}

type Repo struct{ db *sql.DB }

func NewRepo(db *sql.DB) *Repo { return &Repo{db: db} }

const nodeCols = `id, name, monitor_url, created_at, updated_at, log_token_hash IS NOT NULL`

func scanNode(row interface{ Scan(...any) error }) (Node, error) {
	var n Node
	var created, updated int64
	err := row.Scan(&n.ID, &n.Name, &n.MonitorURL, &created, &updated, &n.LogsEnabled)
	n.CreatedAt, n.UpdatedAt = time.Unix(created, 0).UTC(), time.Unix(updated, 0).UTC()
	return n, err
}

func (r *Repo) List(ctx context.Context) ([]Node, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+nodeCols+` FROM nodes ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Node{}
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *Repo) Get(ctx context.Context, id int64) (Node, error) {
	n, err := scanNode(r.db.QueryRowContext(ctx, `SELECT `+nodeCols+` FROM nodes WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNotFound
	}
	return n, err
}

func (r *Repo) Create(ctx context.Context, in Input) (Node, error) {
	if err := in.Normalize(); err != nil {
		return Node{}, err
	}
	now := time.Now().Unix()
	n, err := scanNode(r.db.QueryRowContext(ctx, `INSERT INTO nodes (name, monitor_url, created_at, updated_at)
		VALUES (?, ?, ?, ?) RETURNING `+nodeCols, in.Name, in.MonitorURL, now, now))
	return n, mapErr(err)
}

func (r *Repo) Update(ctx context.Context, id int64, in Input) (Node, error) {
	if err := in.Normalize(); err != nil {
		return Node{}, err
	}
	n, err := scanNode(r.db.QueryRowContext(ctx, `UPDATE nodes SET name = ?, monitor_url = ?, updated_at = ?
		WHERE id = ? RETURNING `+nodeCols, in.Name, in.MonitorURL, time.Now().Unix(), id))
	return n, mapErr(err)
}

// RotateLogToken creates a new log forwarding token for the node and invalidates the previous one.
// Only a hash is stored; the token is returned once.
func (r *Repo) RotateLogToken(ctx context.Context, id int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := logTokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	res, err := r.db.ExecContext(ctx, `UPDATE nodes SET log_token_hash = ?, updated_at = ? WHERE id = ?`,
		hashLogToken(token), time.Now().Unix(), id)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", ErrNotFound
	}
	return token, nil
}

// ByLogToken returns the node that owns token.
func (r *Repo) ByLogToken(ctx context.Context, token string) (Node, error) {
	if !strings.HasPrefix(token, logTokenPrefix) || len(token) > 128 {
		return Node{}, ErrNotFound
	}
	n, err := scanNode(r.db.QueryRowContext(ctx, `SELECT `+nodeCols+` FROM nodes WHERE log_token_hash = ?`, hashLogToken(token)))
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNotFound
	}
	return n, err
}

const logTokenPrefix = "flui_log_"

func hashLogToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func (r *Repo) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM nodes WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotFound
	case strings.Contains(err.Error(), "UNIQUE constraint failed"):
		return ErrDuplicate
	}
	return err
}
