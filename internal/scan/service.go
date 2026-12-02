package scan

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/0xDive/TubePreview/internal/domain"
	"github.com/0xDive/TubePreview/internal/store"
	"github.com/0xDive/TubePreview/internal/youtube"
)

var ErrBusy = errors.New("another scan is running")
var ErrNotFound = errors.New("scan not found")

type Config struct {
	Experimental bool
	APIKey       string
}
type Service struct {
	mu     sync.Mutex
	db     *store.Store
	client fetcher
	cfg    Config
	active *job
	last   *domain.Scan
	wg     sync.WaitGroup
	closed bool
}
type job struct {
	key     string
	value   domain.Scan
	changed chan struct{}
	cancel  context.CancelFunc
}
type fetcher interface {
	Get(context.Context, string, string) ([]byte, int, error)
}

func New(db *store.Store, cfg Config) *Service {
	return &Service{db: db, client: youtube.NewClient(), cfg: cfg}
}

func (s *Service) Capabilities() domain.Capabilities {
	return domain.Capabilities{Locales: youtube.Locales(), Experimental: s.cfg.Experimental, HasAPIKey: s.cfg.APIKey != ""}
}

func VideoID(input string) (string, error) {
	return youtube.ParseVideoID(input)
}

func (s *Service) Start(req domain.Request) (domain.Scan, error) {
	id, err := VideoID(req.Input)
	if err != nil {
		return domain.Scan{}, err
	}
	if req.Mode == "" {
		req.Mode = domain.Quick
	}
	if req.Mode != domain.Quick && req.Mode != domain.Deep {
		return domain.Scan{}, errors.New("mode must be quick or deep")
	}
	locales, err := youtube.ValidateLocales(req.Locales)
	if err != nil {
		return domain.Scan{}, err
	}
	var raw [16]byte
	if _, err = rand.Read(raw[:]); err != nil {
		return domain.Scan{}, err
	}
	now := time.Now().UTC()
	value := domain.Scan{ID: hex.EncodeToString(raw[:]), VideoID: id, Mode: req.Mode, State: domain.Queued, CreatedAt: now, UpdatedAt: now, Probes: []domain.Probe{}, Metadata: []domain.Metadata{}, Warnings: []string{}}
	s.mu.Lock()
	if s.closed || s.active != nil {
		s.mu.Unlock()
		return domain.Scan{}, ErrBusy
	}
	if len(locales) == 0 && req.Mode == domain.Deep {
		locales = youtube.Locales()
	}
	key := strings.Join([]string{"discovery-v12", id, string(req.Mode), strconv.FormatBool(s.cfg.Experimental), strconv.FormatBool(s.cfg.APIKey != ""), strings.Join(locales, ",")}, "/")
	if !req.Refresh {
		cached, err := s.db.Recent(context.Background(), key, now)
		if err == nil {
			s.mu.Unlock()
			return cached, nil
		}
		if !errors.Is(err, store.ErrNotFound) {
			slog.Warn("read scan cache", "error", err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{changed: make(chan struct{}), key: key, value: value, cancel: cancel}
	s.active = j
	s.wg.Add(1)
	s.mu.Unlock()
	go s.run(ctx, j, locales)
	return value, nil
}

func appendLocales(locales, hints []string) []string {
	for _, lang := range hints {
		if youtube.ValidLocale(lang) && !slices.Contains(locales, lang) {
			locales = append(locales, lang)
		}
	}
	return locales
}

func clone(v domain.Scan) domain.Scan {
	// Entries and nested image/metadata values are immutable once published.
	v.Probes = slices.Clone(v.Probes)
	v.Metadata = slices.Clone(v.Metadata)
	v.Warnings = slices.Clone(v.Warnings)
	return v
}

func (s *Service) update(j *job, f func(*domain.Scan)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&j.value)
	j.value.UpdatedAt = time.Now().UTC()
	close(j.changed)
	j.changed = make(chan struct{})
}

// Wait for an actual update, including persistence of the terminal snapshot.
func (s *Service) Wait(ctx context.Context, id string, after time.Time) error {
	s.mu.Lock()
	j := s.active
	if j == nil || j.value.ID != id || !j.value.UpdatedAt.Equal(after) {
		s.mu.Unlock()
		return nil
	}
	changed := j.changed
	s.mu.Unlock()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-changed:
		return nil
	}
}
func (s *Service) Get(ctx context.Context, id string, bestOnly bool) (domain.Scan, error) {
	v, err := s.snapshot(ctx, id)
	if err == nil && bestOnly {
		youtube.HighestRenditions(v.Probes)
	}
	return v, err
}

func (s *Service) snapshot(ctx context.Context, id string) (domain.Scan, error) {
	s.mu.Lock()
	if s.active != nil && s.active.value.ID == id {
		v := clone(s.active.value)
		s.mu.Unlock()
		return v, nil
	}
	if s.last != nil && s.last.ID == id {
		v := clone(*s.last)
		s.mu.Unlock()
		return v, nil
	}
	s.mu.Unlock()
	v, err := s.db.Get(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return v, ErrNotFound
	}
	return v, err
}

// ActiveDisplay returns the current job without loading historical probe logs.
func (s *Service) ActiveDisplay() []domain.DisplayScan {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active == nil {
		return []domain.DisplayScan{}
	}
	return []domain.DisplayScan{domain.Display(s.active.value)}
}

func (s *Service) List(ctx context.Context, compact bool) ([]domain.Scan, error) {
	out, err := s.db.List(ctx, compact)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// SQLite projects persisted rows before decoding them. Only snapshots
	// owned by the service need projection or cloning here.
	prepend := func(v domain.Scan) {
		if compact {
			v = domain.Compact(v)
		} else {
			v = clone(v)
		}
		out = append([]domain.Scan{v}, out...)
	}
	if s.last != nil {
		prepend(*s.last)
	}
	if s.active != nil && !slices.ContainsFunc(out, func(row domain.Scan) bool { return row.ID == s.active.value.ID }) {
		prepend(s.active.value)
	}
	return out, nil
}

func (s *Service) Cancel(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active == nil || s.active.value.ID != id {
		return ErrNotFound
	}
	s.active.cancel()
	return nil
}

func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	if s.active != nil {
		s.active.cancel()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *Service) run(ctx context.Context, j *job, locales []string) {
	defer s.wg.Done()
	defer j.cancel()
	s.update(j, func(v *domain.Scan) { v.State = domain.Running })
	s.discover(ctx, j, locales)
	s.mu.Lock()
	finished := clone(j.value)
	s.mu.Unlock()
	finished.State = finished.ResultState(errors.Is(ctx.Err(), context.Canceled))
	finished.Warnings = append(finished.Warnings, "Coverage is observational; missing URLs do not prove that no alternative exists.")
	if finished.State == domain.Completed || finished.State == domain.Partial {
		finished.Progress = 100
	}
	finished.UpdatedAt = time.Now().UTC()
	persistCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	saveErr := s.db.Save(persistCtx, finished)
	if saveErr != nil {
		slog.Error("persist scan", "scan", finished.ID, "error", saveErr)
		finished.State = domain.Partial
		finished.Warnings = append(finished.Warnings, "Scan history could not be saved; result is available until restart.")
	} else if finished.Reusable() {
		if err := s.db.Remember(persistCtx, j.key, finished); err != nil {
			slog.Warn("save scan cache", "error", err)
		}
	}
	s.mu.Lock()
	if saveErr != nil {
		s.last = &finished
	}
	close(j.changed)
	s.active = nil
	s.mu.Unlock()
	slog.Info("scan finished", "scan", finished.ID, "attempts", finished.Attempted, "state", finished.State, "elapsed_ms", time.Since(finished.CreatedAt).Milliseconds())
}
