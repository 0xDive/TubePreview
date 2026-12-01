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
