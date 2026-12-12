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
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	s := &Store{db: db, assets: assets}
	if _, err = db.Exec(`CREATE TABLE IF NOT EXISTS scans (
		id TEXT PRIMARY KEY, created_at TEXT NOT NULL, snapshot BLOB NOT NULL
	); CREATE INDEX IF NOT EXISTS scans_video ON scans(json_extract(snapshot, '$.videoId'));
	CREATE TABLE IF NOT EXISTS scan_cache (
		request_key TEXT PRIMARY KEY, scan_id TEXT NOT NULL REFERENCES scans(id), expires INTEGER NOT NULL
    );
    CREATE TABLE IF NOT EXISTS scan_access (
        handle TEXT PRIMARY KEY, owner TEXT NOT NULL, scan_id TEXT NOT NULL REFERENCES scans(id)
    );
    CREATE INDEX IF NOT EXISTS scan_report ON scan_access(scan_id);
    CREATE UNIQUE INDEX IF NOT EXISTS scan_owner ON scan_access(owner,scan_id)`); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error                   { return s.db.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }
func (s *Store) Save(ctx context.Context, scan domain.Scan) error {
	return s.SaveShared(ctx, scan, nil)
}

// SaveShared commits one report and all private handles atomically.
func (s *Store) SaveShared(ctx context.Context, scan domain.Scan, owners map[string]string) error {
	body, err := json.Marshal(scan)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, "INSERT INTO scans(id,created_at,snapshot) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET snapshot=excluded.snapshot", scan.ID, scan.CreatedAt.UTC().Format("2006-01-02T15:04:05.000000000Z"), body)
	if err != nil {
		return err
	}
	// A newly supplied working signature must be visible to a subsequent
	// video lookup even if an earlier scan was cached without it.
	for _, p := range scan.Probes {
		if p.Provider == "input-card" && p.Asset != nil && p.Variant > 0 {
			if _, err = tx.ExecContext(ctx, `DELETE FROM scan_cache WHERE scan_id IN
    (SELECT id FROM scans WHERE json_extract(snapshot,'$.videoId')=?)`, scan.VideoID); err != nil {
				return err
			}
			break
		}
	}
	for handle, owner := range owners {
		if _, err = tx.ExecContext(ctx, "INSERT INTO scan_access(handle,owner,scan_id) VALUES(?,?,?)", handle, owner, scan.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Grant(ctx context.Context, handle, owner, id string) (string, error) {
	var actual string
	err := s.db.QueryRowContext(ctx, "INSERT INTO scan_access(handle,owner,scan_id) VALUES(?,?,?) ON CONFLICT(owner,scan_id) DO UPDATE SET owner=excluded.owner RETURNING handle", handle, owner, id).Scan(&actual)
	return actual, err
}

func (s *Store) Resolve(ctx context.Context, owner, handle string) (string, error) {
	var id string
	// Legacy reports have no original session handle. Reusing one from
	// cache creates an alias without invalidating its original URL.
	err := s.db.QueryRowContext(ctx, `SELECT scan_id FROM scan_access WHERE owner=? AND handle=?
        UNION ALL SELECT id FROM scans WHERE id=?
        AND NOT EXISTS(SELECT 1 FROM scan_access WHERE handle=scans.id)`, owner, handle, handle).Scan(&id)
	return id, err
}

type VariantHint struct {
	URL, Locale   string
	Width, Height int
}

// Recent card URLs are hints, never cached evidence in a refreshed report.
// Only directly observed, successfully decoded variants can seed another scan.
func (s *Store) RecentVariants(ctx context.Context, id string) ([]VariantHint, error) {
	// Keep the newest distinct URLs per number and language. Older observations
	// can outlive a report cache entry; a fresh GET decides whether they still work.
	size := domain.PreviewSize()
	rows, err := s.db.QueryContext(ctx, `WITH urls AS (
  SELECT json_extract(p.value,'$.url') AS url, json_extract(p.value,'$.variant') AS number,
   coalesce(json_extract(p.value,'$.requestedLocale'),'') AS locale,
   json_extract(p.value,'$.asset.width') AS width, json_extract(p.value,'$.asset.height') AS height,
   max(scans.created_at) AS observed
  FROM scans JOIN json_each(scans.snapshot,'$.probes') AS p
  WHERE json_extract(scans.snapshot,'$.videoId')=?
   AND json_extract(p.value,'$.provider') IN ('channel-card','search-card','watch-page','recent-card','input-card')
   AND json_extract(p.value,'$.variant')>0 AND width BETWEEN 1 AND ? AND height BETWEEN 1 AND ?
  GROUP BY url,number,locale
 ), ranked AS (
  SELECT *, row_number() OVER (PARTITION BY number,locale ORDER BY observed DESC,url) AS rank FROM urls
 ) SELECT url,locale,width,height FROM ranked WHERE rank<=2 ORDER BY width DESC,height DESC,rank,observed DESC,number`, id, size.Width, size.Height)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VariantHint
	for rows.Next() {
		var p VariantHint
		if err := rows.Scan(&p.URL, &p.Locale, &p.Width, &p.Height); err != nil {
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
	return s.ListFor(ctx, compact, "")
}

func (s *Store) ListFor(ctx context.Context, compact bool, owner string) ([]domain.Scan, error) {
	query := "SELECT snapshot"
	if compact {
		query = `SELECT json_set(snapshot,'$.probes',json(COALESCE((SELECT json_array(json(value))
			FROM json_each(scans.snapshot,'$.probes') WHERE json_extract(value,'$.asset.sha256') IS NOT NULL LIMIT 1),'[]')),'$.warnings',json('[]'),
			'$.metadata',json(COALESCE((SELECT json_array(json_object('provider',json_extract(value,'$.provider'),'title',json_extract(value,'$.title')))
			FROM json_each(scans.snapshot,'$.metadata') WHERE json_extract(value,'$.title') != '' LIMIT 1),'[]')))
			`
	}
	var args []any
	if owner == "" {
		query += " ,id FROM scans"
	} else {
		query += " ,handle FROM scans JOIN scan_access ON scans.id=scan_access.scan_id WHERE owner=?"
		args = append(args, owner)
	}
	query += " ORDER BY created_at DESC LIMIT 20"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Scan, 0)
	for rows.Next() {
		var b []byte
		var scan domain.Scan
		var handle string
		if err := rows.Scan(&b, &handle); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(b, &scan); err != nil {
			return nil, err
		}
		scan.ID = handle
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
	if err := os.Rename(f.Name(), p); err != nil {
		// A concurrent scan may have already published the same digest.
		// Windows can reject a replacement while that file is open.
		if info, statErr := os.Stat(p); statErr == nil && info.Mode().IsRegular() && info.Size() == int64(len(body)) {
			return nil
		}
		return err
	}
	return nil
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
