package store

import (
	"context"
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
	if _, e = s.AssetPath("../tubepreview.db"); e == nil {
		t.Fatal("accepted traversal")
	}
}
