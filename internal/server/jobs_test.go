package server

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ahmettsezis/flui/internal/auth"
	"github.com/ahmettsezis/flui/internal/config"
	"github.com/ahmettsezis/flui/internal/store"
)

func TestBootstrapAdminDoesNotLogPassword(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	svc, err := auth.NewService(st.DB, config.Default().Auth)
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	pwFile := filepath.Join(t.TempDir(), "initial-admin-password")
	if err := bootstrapAdmin(ctx, svc, pwFile, log); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(pwFile)
	if err != nil {
		t.Fatal(err)
	}
	pw := strings.TrimSpace(string(content))
	if pw == "" {
		t.Fatal("password file is empty")
	}
	if fi, err := os.Stat(pwFile); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("password file mode = %v, err = %v", fi.Mode().Perm(), err)
	}
	if strings.Contains(buf.String(), pw) {
		t.Error("log output contains the initial admin password")
	}
	if !strings.Contains(buf.String(), pwFile) {
		t.Error("log output should point to the password file")
	}

	// Second start: admin exists, nothing is written or logged again.
	buf.Reset()
	if err := bootstrapAdmin(ctx, svc, pwFile, log); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 0 {
		t.Errorf("unexpected log output on second bootstrap: %s", buf.String())
	}
}
