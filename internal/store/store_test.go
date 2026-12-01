package store

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/0xDive/TubePreview/internal/domain"
)

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	v := domain.Scan{ID: "test", VideoID: "dQw4w9WgXcQ", State: domain.Completed, CreatedAt: time.Now()}
	if e = s.Save(context.Background(), v); e != nil {
		t.Fatal(e)
	}
	s.Close()
	s, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	got, e := s.Get(context.Background(), "test")
	if e != nil || got.VideoID != v.VideoID {
		t.Fatalf("%+v %v", got, e)
	}
	if _, _, e = s.OpenAsset("../tubepreview.db"); e == nil {
		t.Fatal("accepted traversal")
	}
}

// Compact is the reference projection. The SQLite implementation avoids
// transferring full histories into Go and must yield the same wire values.
func TestCompactHistoryMatchesDomain(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	for _, v := range []domain.Scan{
		{ID: "empty"},
		{ID: "mixed", State: domain.Partial, Progress: 100, Attempted: 4, Planned: 4,
			Warnings: []string{"history warning"},
			Probes:   []domain.Probe{{Outcome: "blocked"}, {URL: "first", Asset: &domain.Asset{SHA256: "a"}}, {URL: "second", Asset: &domain.Asset{SHA256: "b"}}},
			Metadata: []domain.Metadata{{Description: "no title"}, {Provider: "watch-page", Title: "first", Tags: []string{"hidden"}}, {Title: "second"}},
		},
	} {
		if err := s.Save(ctx, v); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.List(ctx, true)
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows=%d err=%v", len(rows), err)
	}
	for _, row := range rows {
		full, err := s.Get(ctx, row.ID)
		if err != nil {
			t.Fatal(err)
		}
		if want := domain.Compact(full); !reflect.DeepEqual(row, want) {
			t.Fatalf("%s: got %+v want %+v", row.ID, row, want)
		}
	}
}
