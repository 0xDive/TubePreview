package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	_ "github.com/mattn/go-sqlite3"

	"github.com/0xDive/TubePreview/internal/domain"
)

type Store struct {
	db     *sql.DB
	assets string
}

var shaPattern = regexp.MustCompile("^[a-f0-9]{64}$")

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	assets := filepath.Join(dir, "assets")
	if err := os.MkdirAll(assets, 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", filepath.Join(dir, "tubepreview.db")+"?_busy_timeout=5000&_journal_mode=WAL&_foreign_keys=on")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, assets: assets}
	if _, err = db.Exec(`CREATE TABLE IF NOT EXISTS scans (
		id TEXT PRIMARY KEY, created_at TEXT NOT NULL, snapshot BLOB NOT NULL
	)`); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error                   { return s.db.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }
func (s *Store) Save(ctx context.Context, scan domain.Scan) error {
	body, err := json.Marshal(scan)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO scans(id,created_at,snapshot) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET snapshot=excluded.snapshot", scan.ID, scan.CreatedAt.UTC().Format("2006-01-02T15:04:05.000000000Z"), body)
	return err
}

func (s *Store) Get(ctx context.Context, id string) (domain.Scan, error) {
	var out domain.Scan
	var b []byte
	err := s.db.QueryRowContext(ctx, "SELECT snapshot FROM scans WHERE id=?", id).Scan(&b)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(b, &out)
	return out, err
}

func (s *Store) List(ctx context.Context) ([]domain.Scan, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT snapshot FROM scans ORDER BY created_at DESC LIMIT 20")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Scan, 0)
	for rows.Next() {
		var b []byte
		var scan domain.Scan
		if err := rows.Scan(&b); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(b, &scan); err != nil {
			return nil, err
		}
		out = append(out, scan)
	}
	return out, rows.Err()
}

func (s *Store) PutAsset(a domain.Asset, body []byte) error {
	if !shaPattern.MatchString(a.SHA256) {
		return errors.New("invalid asset digest")
	}
	p := filepath.Join(s.assets, a.SHA256)
	if _, err := os.Stat(p); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.CreateTemp(s.assets, ".tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(body); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), p)
}

func (s *Store) AssetPath(sha string) (string, error) {
	if !shaPattern.MatchString(sha) {
		return "", fmt.Errorf("invalid asset digest")
	}
	return filepath.Join(s.assets, sha), nil
}
