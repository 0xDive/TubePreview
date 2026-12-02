package domain

import "testing"

func TestResultStateAndReuse(t *testing.T) {
	withAsset := Probe{Asset: &Asset{}}
	for _, tc := range []struct {
		name     string
		probes   []Probe
		metadata []Metadata
		canceled bool
		want     State
		reuse    bool
	}{
		{"empty", nil, nil, false, Failed, false},
		{"refused without evidence", []Probe{{Outcome: "blocked"}}, nil, false, Failed, false},
		{"metadata only", nil, []Metadata{{}}, false, Completed, false},
		{"one missing", []Probe{withAsset, {Outcome: "not_found"}}, nil, false, Completed, true},
		{"unavailable", []Probe{withAsset, {Outcome: "unavailable"}}, nil, false, Partial, true},
		{"cooldown", []Probe{{Outcome: "skipped_cooldown"}}, []Metadata{{}}, false, Partial, false},
		{"canceled with evidence", []Probe{withAsset}, nil, true, Canceled, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := Scan{Probes: tc.probes, Metadata: tc.metadata}
			s.State = s.ResultState(tc.canceled)
			if s.State != tc.want || s.Reusable() != tc.reuse {
				t.Fatalf("state=%s reusable=%v", s.State, s.Reusable())
			}
		})
	}
}

func TestDisplayKeepsBestSizePerNumberAndLocale(t *testing.T) {
	scan := Scan{}
	add := func(number int, locale, pixels string, width, height int) {
		scan.Probes = append(scan.Probes, Probe{Provider: "search-card", Variant: number, ObservedLocale: locale, Asset: &Asset{PixelSHA256: pixels, Width: width, Height: height}})
	}
	add(1, "", "tiny", 360, 202)
	add(1, "", "large", 720, 404)
	add(1, "", "other", 720, 404)
	add(1, "ru", "localized", 360, 202)
	add(2, "", "small", 720, 404)
	add(2, "", "maxres", 1280, 720)
	add(0, "", "ordinary", 720, 404)
	got := Display(scan).Covers
	want := []string{"large", "other", "localized", "maxres"}
	if len(got) != len(want) {
		t.Fatalf("covers: %+v", got)
	}
	for i, pixels := range want {
		if got[i].Asset.PixelSHA256 != pixels {
			t.Fatalf("cover %d: %+v", i, got[i])
		}
	}
}
