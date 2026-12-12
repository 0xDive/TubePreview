package scan

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"hash/maphash"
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

var ErrBusy = errors.New("scan queue is full")
var ErrStorage = errors.New("scan unavailable")
var ErrNotFound = errors.New("scan not found")

const DefaultWorkers = 10
const DefaultQueue = 1000

// Bound fan-out separately so subscribers never consume a waiting job slot.
const maxSubscribers = 1024

type Config struct {
	Workers, Queue int
	Experimental   bool
	APIKey         string
}
type Service struct {
	mu         sync.Mutex
	db         *store.Store
	client     fetcher
	cfg        Config
	admit      [64]sync.Mutex
	seed       maphash.Seed
	imageSlots chan struct{}
	pageSlots  chan struct{}
	active     map[string]*job
	byKey      map[string]*job
	pending    []*job
	running    int
	unsaved    []*job
	wg         sync.WaitGroup
	closed     bool
}
type job struct {
	owners             map[string]string // private handle -> browser session
	locales            []string
	card               youtube.Candidate
	started, finishing bool
	key                string
	value              domain.Scan
	changed            chan struct{}
	cancel             context.CancelFunc
}
type fetcher interface {
	Get(context.Context, string, string) ([]byte, int, error)
}

func New(db *store.Store, cfg Config) *Service {
	if cfg.Workers <= 0 {
		cfg.Workers = DefaultWorkers
	}
	if cfg.Queue <= 0 {
		cfg.Queue = DefaultQueue
	}
	return &Service{
		db: db, client: youtube.NewClient(), cfg: cfg, seed: maphash.MakeSeed(),
		active: make(map[string]*job), byKey: make(map[string]*job),
		imageSlots: make(chan struct{}, 10), pageSlots: make(chan struct{}, 4),
	}
}

// Stripe by cache key so unrelated searches can read SQLite concurrently.
func (s *Service) admission(key string) *sync.Mutex {
	return &s.admit[maphash.String(s.seed, key)%uint64(len(s.admit))]
}

func (s *Service) Capabilities() domain.Capabilities {
	return domain.Capabilities{Locales: youtube.Locales(), Experimental: s.cfg.Experimental, HasAPIKey: s.cfg.APIKey != ""}
}

func VideoID(input string) (string, error) {
	return youtube.ParseVideoID(input)
}

func (s *Service) Start(req domain.Request) (domain.Scan, error) {
	return s.StartFor(context.Background(), req)
}

type ownerKey struct{}

func WithOwner(ctx context.Context, owner string) context.Context {
	return context.WithValue(ctx, ownerKey{}, owner)
}

func ownerOf(ctx context.Context) string {
	owner, _ := ctx.Value(ownerKey{}).(string)
	return owner
}

func (s *Service) StartFor(ctx context.Context, req domain.Request) (domain.Scan, error) {
	owner := ownerOf(ctx)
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
	if len(locales) == 0 && req.Mode == domain.Deep {
		locales = youtube.Locales()
	}
	key := strings.Join([]string{"discovery-v13", id, string(req.Mode), strconv.FormatBool(s.cfg.Experimental), strconv.FormatBool(s.cfg.APIKey != ""), strings.Join(locales, ",")}, "/")
	_, card := youtube.CardInput(req.Input)
	if card.URL != "" {
		// A concurrent scan for the video alone would never see this signature.
		key += "/" + card.URL
	}
	// Serialize cache misses with publication so a completed job cannot slip
	// between the SQLite lookup and in-flight registration. Progress uses mu only.
	gate := s.admission(key)
	gate.Lock()
	defer gate.Unlock()
	if ctx.Err() != nil {
		return domain.Scan{}, ctx.Err()
	}
	s.mu.Lock()
	closed := s.closed
	s.mu.Unlock()
	if closed {
		return domain.Scan{}, ErrBusy
	}
	if !req.Refresh && card.URL == "" {
		cached, err := s.db.Recent(ctx, key, time.Now())
		if err == nil {
			if owner != "" {
				cached.ID, err = s.db.Grant(ctx, value.ID, owner, cached.ID)
			}
			if err != nil {
				return domain.Scan{}, ErrStorage
			}
			return cached, nil
		}
		if !errors.Is(err, store.ErrNotFound) {
			slog.Warn("read scan cache", "error", err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return domain.Scan{}, ErrBusy
	}
	if ctx.Err() != nil {
		return domain.Scan{}, ctx.Err()
	}
	if j := s.byKey[key]; j != nil {
		for handle, existing := range j.owners {
			if existing == owner {
				return j.snapshot(handle), nil
			}
		}
		if len(j.owners) >= maxSubscribers {
			return domain.Scan{}, ErrBusy
		}
		j.owners[value.ID] = owner
		s.active[value.ID] = j
		return j.snapshot(value.ID), nil
	}
	if len(s.pending) >= s.cfg.Queue {
		return domain.Scan{}, ErrBusy
	}
	j := &job{changed: make(chan struct{}), key: key, value: value, locales: locales, card: card, owners: map[string]string{value.ID: owner}}
	s.active[value.ID] = j
	s.byKey[key] = j
	s.pending = append(s.pending, j)
	s.dispatch()
	return value, nil
}

func (j *job) snapshot(id string) domain.Scan {
	v := clone(j.value)
	v.ID = id
	return v
}

// Called with mu held. Only running scans allocate workers.
func (s *Service) dispatch() {
	for !s.closed && s.running < s.cfg.Workers && len(s.pending) > 0 {
		j := s.pending[0]
		s.pending[0] = nil
		s.pending = s.pending[1:]
		s.running++
		j.started = true
		ctx, cancel := context.WithCancel(context.Background())
		j.cancel = cancel
		s.wg.Add(1)
		go s.run(ctx, j, j.locales)
	}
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
	j := s.active[id]
	if j == nil || j.owners[id] != ownerOf(ctx) || !j.value.UpdatedAt.Equal(after) {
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
	owner := ownerOf(ctx)
	if j := s.active[id]; j != nil {
		defer s.mu.Unlock()
		if j.owners[id] != owner {
			return domain.Scan{}, ErrNotFound
		}
		return j.snapshot(id), nil
	}
	for _, j := range s.unsaved {
		if o, ok := j.owners[id]; ok && o == owner {
			s.mu.Unlock()
			return j.snapshot(id), nil
		}
	}
	s.mu.Unlock()
	canonical := id
	if owner != "" {
		var err error
		canonical, err = s.db.Resolve(ctx, owner, id)
		if errors.Is(err, store.ErrNotFound) {
			return domain.Scan{}, ErrNotFound
		}
		if err != nil {
			return domain.Scan{}, err
		}
	}
	v, err := s.db.Get(ctx, canonical)
	if errors.Is(err, store.ErrNotFound) {
		return v, ErrNotFound
	}
	v.ID = id
	return v, err
}

func (s *Service) live(ctx context.Context, includeUnsaved bool) []domain.Scan {
	s.mu.Lock()
	defer s.mu.Unlock()
	owner := ownerOf(ctx)
	var rows []domain.Scan
	for id, j := range s.active {
		if j.owners[id] == owner {
			rows = append(rows, j.snapshot(id))
		}
	}
	if includeUnsaved {
		for _, j := range s.unsaved {
			for id, o := range j.owners {
				if o == owner {
					rows = append(rows, j.snapshot(id))
				}
			}
		}
	}
	slices.SortFunc(rows, func(a, b domain.Scan) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return rows
}

func (s *Service) ActiveDisplay(ctx context.Context) []domain.DisplayScan {
	rows := s.live(ctx, false)
	out := make([]domain.DisplayScan, 0, len(rows))
	for _, v := range rows {
		out = append(out, domain.Display(v))
	}
	return out
}

func (s *Service) List(ctx context.Context, compact bool) ([]domain.Scan, error) {
	live := s.live(ctx, true)
	rows, err := s.db.ListFor(ctx, compact, ownerOf(ctx))
	if err != nil {
		return nil, err
	}
	out := make([]domain.Scan, 0, len(live)+len(rows))
	for _, v := range live {
		if slices.ContainsFunc(rows, func(row domain.Scan) bool { return row.ID == v.ID }) {
			continue
		}
		if compact {
			v = domain.Compact(v)
		}
		out = append(out, v)
	}
	return append(out, rows...), nil
}

func (s *Service) Cancel(id string) error { return s.CancelFor(context.Background(), id) }

func (s *Service) CancelFor(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.active[id]
	if j == nil || j.owners[id] != ownerOf(ctx) || j.finishing {
		return ErrNotFound
	}
	if len(j.owners) > 1 {
		// Detach just this subscriber and publish its own terminal snapshot.
		detached := &job{value: j.snapshot(id), owners: map[string]string{id: j.owners[id]}, changed: make(chan struct{})}
		delete(j.owners, id)
		s.active[id] = detached
		close(j.changed)
		j.changed = make(chan struct{})
		s.finishCanceled(detached)
		return nil
	}
	if s.byKey[j.key] == j {
		delete(s.byKey, j.key)
	}
	if j.started {
		j.cancel()
	} else {
		s.pending = slices.DeleteFunc(s.pending, func(other *job) bool { return other == j })
		s.finishCanceled(j)
	}
	return nil
}

func (s *Service) finishCanceled(j *job) {
	j.finishing = true
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.finish(j, true)
	}()
}

func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	pending := s.pending
	s.pending = nil
	for _, j := range pending {
		j.finishing = true
	}
	if len(pending) > 0 {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			for _, j := range pending {
				s.finish(j, true)
			}
		}()
	}
	for _, j := range s.active {
		if j.started {
			j.cancel()
		}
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
	j.finishing = true
	canceled := ctx.Err() != nil
	s.mu.Unlock()
	s.finish(j, canceled)
}

func (s *Service) finish(j *job, canceled bool) {
	gate := s.admission(j.key)
	gate.Lock()
	defer gate.Unlock()
	finished := clone(j.value)
	// A detached subscriber may already have saved the original handle.
	for handle := range j.owners {
		finished.ID = handle
		break
	}
	finished.State = finished.ResultState(canceled)
	finished.Warnings = append(finished.Warnings, "Coverage is observational; missing URLs do not prove that no alternative exists.")
	if finished.State == domain.Completed || finished.State == domain.Partial {
		finished.Progress = 100
	}
	finished.UpdatedAt = time.Now().UTC()
	persistCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	saveErr := s.db.SaveShared(persistCtx, finished, j.owners)
	if saveErr != nil {
		slog.Error("persist scan", "scan", finished.ID, "error", saveErr)
		if !canceled {
			finished.State = domain.Partial
		}
		finished.Warnings = append(finished.Warnings, "Scan history could not be saved; result is temporarily available in memory.")
	} else if j.card.URL == "" && finished.Reusable() {
		if err := s.db.Remember(persistCtx, j.key, finished); err != nil {
			slog.Warn("save scan cache", "error", err)
		}
	}
	s.mu.Lock()
	if saveErr != nil {
		j.value = finished
		s.unsaved = append(s.unsaved, j)
		if len(s.unsaved) > 20 {
			s.unsaved = slices.Delete(s.unsaved, 0, 1)
		}
	}
	close(j.changed)
	for handle := range j.owners {
		delete(s.active, handle)
	}
	if s.byKey[j.key] == j {
		delete(s.byKey, j.key)
	}
	if j.started {
		s.running--
	}
	s.dispatch()
	s.mu.Unlock()
	slog.Info("scan finished", "scan", finished.ID, "attempts", finished.Attempted, "state", finished.State, "elapsed_ms", time.Since(finished.CreatedAt).Milliseconds())
}
