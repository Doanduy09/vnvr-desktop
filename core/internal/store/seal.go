package store

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/vnvr-app/vnvr-desktop/core/internal/vault"
)

// SealKey is where the key of the encrypted settings lives in the vault;
// backups carry it, or a restored database could not be read.
const SealKey = "settings/key"

// sealedPrefixes are the settings kept encrypted: what AI looks for and
// where, the services it asks, and the user's scenarios.
var sealedPrefixes = []string{"ai.", "flows.", "mcp."}

const sealMark = "sealed:1:"

type sealer struct {
	aead cipher.AEAD
	err  error // the key cannot be read
}

func sealedSetting(key string) bool {
	for _, p := range sealedPrefixes {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}

// Seal encrypts the settings of sealedPrefixes from now on, and those
// already there. When the key is lost, what was sealed stays unreadable and
// nothing is written over it: the error says so and the store works on.
func (s *SQLite) Seal(ctx context.Context, v vault.Vault) error {
	k, err := v.Get(SealKey)
	if errors.Is(err, vault.ErrNotFound) {
		var n int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM settings WHERE value LIKE ? || '%'`, sealMark).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			k = make([]byte, 32)
			if _, err = rand.Read(k); err == nil {
				err = v.Put(SealKey, k)
			}
		}
	}
	var block cipher.Block
	if err == nil {
		block, err = aes.NewCipher(k)
	}
	x := &sealer{}
	if err == nil {
		x.aead, err = cipher.NewGCM(block)
	}
	if err != nil {
		x.err = fmt.Errorf("store: key of the encrypted settings: %w", err)
	}
	s.seal = x
	if x.err != nil {
		return x.err
	}
	return s.sealOld(ctx)
}

// Sealed reports whether those settings are encrypted and readable.
func (s *SQLite) Sealed() bool { return s.seal != nil && s.seal.err == nil }

func (s *SQLite) sealOld(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return err
	}
	old := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			rows.Close()
			return err
		}
		if sealedSetting(k) && v != "" && !strings.HasPrefix(v, sealMark) {
			old[k] = v
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(old) == 0 {
		return err
	}
	// The plain text must not stay behind in the file's free pages.
	if _, err := s.db.ExecContext(ctx, `PRAGMA secure_delete = ON`); err != nil {
		return err
	}
	for k, v := range old {
		if err := s.SetSetting(ctx, k, v); err != nil {
			return err
		}
	}
	_, err = s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}

func (s *SQLite) sealed(key, value string) (string, error) {
	if s.seal == nil || value == "" || !sealedSetting(key) {
		return value, nil
	}
	if s.seal.err != nil {
		return "", s.seal.err
	}
	a := s.seal.aead
	nonce := make([]byte, a.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return sealMark + base64.StdEncoding.EncodeToString(a.Seal(nonce, nonce, []byte(value), []byte(key))), nil
}

func (s *SQLite) unsealed(key, value string) (string, error) {
	b64, ok := strings.CutPrefix(value, sealMark)
	if !ok || !sealedSetting(key) {
		return value, nil
	}
	if s.seal == nil {
		return "", errors.New("store: the setting is encrypted")
	}
	if s.seal.err != nil {
		return "", s.seal.err
	}
	b, err := base64.StdEncoding.DecodeString(b64)
	a := s.seal.aead
	if err != nil || len(b) < a.NonceSize() {
		return "", errors.New("store: damaged setting")
	}
	plain, err := a.Open(nil, b[:a.NonceSize()], b[a.NonceSize():], []byte(key))
	if err != nil {
		return "", fmt.Errorf("store: setting %q cannot be decrypted", key)
	}
	return string(plain), nil
}
