package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ahmettsezis/flui/internal/nodelogs"
	"github.com/ahmettsezis/flui/internal/nodes"
)

const (
	maxIngestBody  = 1 << 20
	maxLogsPerPage = 500
)

// ingestLogs receives Fluentd's own log lines from out_http. It authenticates with the node's log token
// instead of a session, so it is not subject to the session CSRF checks.
func (s *server) ingestLogs(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		s.ingestUnauthorized(w, false)
		return
	}
	n, err := s.Nodes.ByLogToken(r.Context(), strings.TrimSpace(token))
	if errors.Is(err, nodes.ErrNotFound) {
		s.Logger.Warn("log ingest with invalid token", "remote", s.clientIP(r))
		s.ingestUnauthorized(w, true)
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if !s.ingestLimiter.Allow(strconv.FormatInt(n.ID, 10)) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "too many log requests for this node")
		return
	}
	now := time.Now()
	entries, err := nodelogs.Parse(http.MaxBytesReader(w, r.Body, maxIngestBody), now)
	var mbe *http.MaxBytesError
	switch {
	case errors.As(err, &mbe):
		writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
		return
	case errors.Is(err, nodelogs.ErrTooMany):
		writeError(w, http.StatusRequestEntityTooLarge, err.Error())
		return
	case err != nil:
		writeError(w, http.StatusBadRequest, nodelogs.ErrBadInput.Error())
		return
	}
	if err := nodelogs.Insert(r.Context(), s.SQL, n.ID, now, entries); err != nil {
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) ingestUnauthorized(w http.ResponseWriter, tokenSent bool) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="flui"`)
	if tokenSent {
		writeError(w, http.StatusUnauthorized, "invalid log token")
	} else {
		writeError(w, http.StatusUnauthorized, "log token required")
	}
}

func (s *server) nodeLogs(w http.ResponseWriter, r *http.Request) {
	id, ok := s.nodeID(w, r)
	if !ok {
		return
	}
	if _, err := s.Nodes.Get(r.Context(), id); s.nodeErr(w, r, err) {
		return
	}
	q := r.URL.Query()
	after, err := strconv.ParseInt(q.Get("after"), 10, 64)
	if q.Get("after") == "" {
		after, err = 0, nil
	}
	limit, lerr := strconv.Atoi(q.Get("limit"))
	if q.Get("limit") == "" {
		limit, lerr = maxLogsPerPage, nil
	}
	if err != nil || after < 0 || lerr != nil || limit < 1 || limit > maxLogsPerPage {
		writeError(w, http.StatusBadRequest, "after must be a log ID and limit between 1 and 500")
		return
	}
	logs, err := nodelogs.List(r.Context(), s.SQL, id, after, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

// rotateLogToken issues a new log token for a node and returns the full snippet that contains it.
func (s *server) rotateLogToken(w http.ResponseWriter, r *http.Request) {
	id, ok := s.nodeID(w, r)
	if !ok {
		return
	}
	token, err := s.Nodes.RotateLogToken(r.Context(), id)
	if s.nodeErr(w, r, err) {
		return
	}
	n, err := s.Nodes.Get(r.Context(), id)
	if s.nodeErr(w, r, err) {
		return
	}
	s.audit(r, "node.log_token_rotate", n)
	writeJSON(w, http.StatusOK, nodeResponse{Node: n, Status: s.Collector.Status(n.ID), Snippet: s.snippet(n, token)})
}

func (s *server) snippet(n nodes.Node, logToken string) string {
	base := strings.TrimSuffix(s.PublicURL, "/")
	if base == "" {
		base = "https://flui.example.com:8443"
	}
	return nodes.Snippet(n, base+"/api/v1/ingest/logs", logToken)
}
