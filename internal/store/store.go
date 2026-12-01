package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/0xDive/TubePreview/internal/domain"
)

type Store struct {
	db     *sql.DB
	assets string
}

// ErrNotFound identifies an absent report or reusable cache entry.
var ErrNotFound = sql.ErrNoRows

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
	); CREATE INDEX IF NOT EXISTS scans_video ON scans(json_extract(snapshot, '$.videoId'));
	CREATE TABLE IF NOT EXISTS scan_cache (
		request_key TEXT PRIMARY KEY, scan_id TEXT NOT NULL REFERENCES scans(id), expires INTEGER NOT NULL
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

type VariantHint struct {
	URL, Locale string
}

// Recent card URLs are hints, never cached evidence in a refreshed report.
// Only directly observed, successfully decoded variants can seed another scan.
func (s *Store) RecentVariants(ctx context.Context, id string) ([]VariantHint, error) {
	// Keep the newest distinct URLs per number and language. Older observations
	// can outlive a report cache entry; a fresh GET decides whether they still work.
	size := domain.PreviewSize()
	rows, err := s.db.QueryContext(ctx, `WITH urls AS (
  SELECT json_extract(p.value,'$.url') AS url, json_extract(p.value,'$.variant') AS number,
   json_extract(p.value,'$.requestedLocale') AS locale,
   max(scans.created_at) AS observed
  FROM scans JOIN json_each(scans.snapshot,'$.probes') AS p
  WHERE json_extract(scans.snapshot,'$.videoId')=?
   AND json_extract(p.value,'$.provider') IN ('channel-card','search-card','recent-card')
   AND json_extract(p.value,'$.variant')>0 AND json_extract(p.value,'$.asset.width')=? AND json_extract(p.value,'$.asset.height')=?
  GROUP BY url,number,locale
 ), ranked AS (
  SELECT *, row_number() OVER (PARTITION BY number,locale ORDER BY observed DESC,url) AS rank FROM urls
 ) SELECT url,locale FROM ranked WHERE rank<=2 ORDER BY rank,observed DESC,number`, id, size.Width, size.Height)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VariantHint
	for rows.Next() {
		var p VariantHint
		if err := rows.Scan(&p.URL, &p.Locale); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type LocalizedHint struct {
	URL, Locale, RequestedLocale string
}

func (s *Store) KnownLocalizedCovers(ctx context.Context, id string) ([]LocalizedHint, error) {
	size := domain.PreviewSize()
	rows, err := s.db.QueryContext(ctx, `WITH observations AS (
	  SELECT json_extract(p.value,'$.url') AS url,
	   json_extract(p.value,'$.observedLocale') AS locale,
	   json_extract(p.value,'$.requestedLocale') AS requested,
		   ROW_NUMBER() OVER (PARTITION BY json_extract(p.value,'$.observedLocale'), coalesce(json_extract(p.value,'$.variant'),0)
	    ORDER BY scans.created_at DESC, json_extract(p.value,'$.url')) AS rank
	  FROM scans JOIN json_each(scans.snapshot,'$.probes') AS p
	  WHERE json_extract(scans.snapshot,'$.videoId')=?
	   AND json_extract(p.value,'$.kind')=?
	   AND json_extract(p.value,'$.observedLocale') <> ''
	   AND json_extract(p.value,'$.asset.width')=? AND json_extract(p.value,'$.asset.height')=?
	) SELECT url,locale,coalesce(nullif(requested,''),locale) FROM observations WHERE rank=1 ORDER BY locale,url`, id, domain.ThumbnailLocalized, size.Width, size.Height)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LocalizedHint
	for rows.Next() {
		var hint LocalizedHint
		if err := rows.Scan(&hint.URL, &hint.Locale, &hint.RequestedLocale); err != nil {
			return nil, err
		}
		out = append(out, hint)
	}
	return out, rows.Err()
}

func (s *Store) Recent(ctx context.Context, key string, now time.Time) (domain.Scan, error) {
	var id string
	if err := s.db.QueryRowContext(ctx, "SELECT scan_id FROM scan_cache WHERE request_key=? AND expires>?", key, now.Unix()).Scan(&id); err != nil {
		return domain.Scan{}, err
	}
	return s.Get(ctx, id)
}

func (s *Store) Remember(ctx context.Context, key string, v domain.Scan) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO scan_cache(request_key,scan_id,expires) VALUES(?,?,?) ON CONFLICT(request_key) DO UPDATE SET scan_id=excluded.scan_id,expires=excluded.expires", key, v.ID, v.UpdatedAt.Add(5*time.Minute).Unix())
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

func (s *Store) List(ctx context.Context, compact bool) ([]domain.Scan, error) {
	query := "SELECT snapshot FROM scans ORDER BY created_at DESC LIMIT 20"
	if compact {
		query = `SELECT json_set(snapshot,'$.probes',json(COALESCE((SELECT json_array(json(value))
			FROM json_each(scans.snapshot,'$.probes') WHERE json_extract(value,'$.asset.sha256') IS NOT NULL LIMIT 1),'[]')),'$.warnings',json('[]'),
			'$.metadata',json(COALESCE((SELECT json_array(json_object('provider',json_extract(value,'$.provider'),'title',json_extract(value,'$.title')))
			FROM json_each(scans.snapshot,'$.metadata') WHERE json_extract(value,'$.title') != '' LIMIT 1),'[]')))
			FROM scans ORDER BY created_at DESC LIMIT 20`
	}
	rows, err := s.db.QueryContext(ctx, query)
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
	p, err := s.assetPath(a.SHA256)
	if err != nil {
		return err
	}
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

func (s *Store) assetPath(sha string) (string, error) {
	if !shaPattern.MatchString(sha) {
		return "", errors.New("invalid asset digest")
	}
	return filepath.Join(s.assets, sha), nil
}

// OpenAsset returns an open regular file and its modification time for range
// and conditional requests. The caller owns the returned handle.
func (s *Store) OpenAsset(sha string) (*os.File, time.Time, error) {
	path, err := s.assetPath(sha)
	if err != nil {
		return nil, time.Time{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	info, err := f.Stat()
	if err == nil && info.Mode().IsRegular() {
		return f, info.ModTime(), nil
	}
	f.Close()
	if err == nil {
		err = errors.New("asset is not a regular file")
	}
	return nil, time.Time{}, err
}
