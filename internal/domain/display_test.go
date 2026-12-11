package domain

import (
	"fmt"
	"slices"
	"testing"
)

func TestDisplayTagOrder(t *testing.T) {
	got := Display(Scan{Metadata: []Metadata{
		{Provider: "watch-page", Tags: []string{" z ", "video", "  ", "z"}},
		{Provider: "watch-page", Tags: []string{"video ", "a", "Video"}},
	}})
	if !got.TagsKnown || !slices.Equal(got.Tags, []string{"z", "video", "a", "Video"}) {
		t.Fatalf("unexpected tags: %v", got.Tags)
	}
}

// A watch page often repeats the same video tags in every requested language.
func BenchmarkDisplay(b *testing.B) {
	for _, locales := range []int{2, 80} {
		b.Run(fmt.Sprintf("%d-languages", locales), func(b *testing.B) {
			var scan Scan
			for i := range locales {
				m := Metadata{Provider: "watch-page", Title: "Video", TitleLocale: fmt.Sprint(i)}
				for n := range 32 {
					m.Tags = append(m.Tags, fmt.Sprintf("tag-%02d", n))
				}
				scan.Metadata = append(scan.Metadata, m)
			}
			b.ReportAllocs()
			for b.Loop() {
				Display(scan)
			}
		})
	}
}
