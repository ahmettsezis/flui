ALTER TABLE nodes ADD COLUMN log_token_hash BLOB;
CREATE UNIQUE INDEX nodes_log_token ON nodes (log_token_hash);

CREATE TABLE node_logs (
    id          INTEGER PRIMARY KEY,
    node_id     INTEGER NOT NULL REFERENCES nodes (id) ON DELETE CASCADE,
    ts          INTEGER NOT NULL,
    received_at INTEGER NOT NULL,
    level       TEXT NOT NULL CHECK (level IN ('warn', 'error', 'fatal')),
    plugin_id   TEXT NOT NULL,
    message     TEXT NOT NULL
) STRICT;
CREATE INDEX node_logs_node_id ON node_logs (node_id, id);
CREATE INDEX node_logs_received ON node_logs (received_at);
