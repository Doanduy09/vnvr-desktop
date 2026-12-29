package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vnvr-app/vnvr-desktop/core/internal/vault"
)

type memVault map[string][]byte

func (m memVault) Put(k string, b []byte) error { m[k] = b; return nil }
func (m memVault) Delete(k string) error        { delete(m, k); return nil }
func (m memVault) Get(k string) ([]byte, error) {
	if b, ok := m[k]; ok {
		return b, nil
	}
	return nil, vault.ErrNotFound
}

func TestSealSettings(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "core.db")
	open := func() *SQLite {
		s, err := OpenSQLite(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	secret := strings.Repeat("back-door ", 50)
	for k, v := range map[string]string{"ai.channel.d1.1": secret, "ui.theme": "dark", "ai.empty": ""} {
		if err := s.SetSetting(ctx, k, v); err != nil {
			t.Fatal(err)
		}
	}
	v := memVault{}
	if err := s.Seal(ctx, v); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(ctx, "flows.list", secret); err != nil {
		t.Fatal(err)
	}
	s.Close()
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if b, _ := os.ReadFile(filepath.Join(dir, f.Name())); bytes.Contains(b, []byte("back-door")) {
			t.Errorf("plain text left in %s", f.Name())
		}
	}
	s = open()
	if err := s.Seal(ctx, v); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"ai.channel.d1.1": secret, "flows.list": secret, "ui.theme": "dark", "ai.empty": ""} {
		if got, err := s.GetSetting(ctx, k); err != nil || got != want {
			t.Errorf("%s = %q, %v", k, got, err)
		}
	}
	// A value moved to another key does not open.
	if _, err := s.db.Exec(`UPDATE settings SET value = (SELECT value FROM settings WHERE key = 'flows.list') WHERE key = 'ai.empty'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetSetting(ctx, "ai.empty"); err == nil {
		t.Error("a moved value opened")
	}
	s.Close()
	// Key lost: nothing readable, nothing written over, the rest works.
	s = open()
	defer s.Close()
	lost := memVault{}
	if err := s.Seal(ctx, lost); !errors.Is(err, vault.ErrNotFound) || len(lost) != 0 {
		t.Fatalf("%v, vault %v", err, lost)
	}
	if err := s.SetSetting(ctx, "flows.list", "new"); err == nil {
		t.Error("wrote over sealed settings")
	}
	if got, err := s.GetSetting(ctx, "ui.theme"); err != nil || got != "dark" {
		t.Error(got, err)
	}
}
