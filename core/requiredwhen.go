package memkit

import "encoding/json"

// requiredWhenOrder is the canonical field order for a required-edge constraint
// as every face renders it: status, then min. The generated RequiredWhen struct
// orders its fields alphabetically (min, status); these marshalers pin the
// face-facing order so `pack show` is a stable skill contract (DR-017) without a
// parallel view type (R-NODUP) — one model, its output order fixed by a method.
type requiredWhenOrder struct {
	Status []Status `json:"status" yaml:"status"`
	Min    int      `json:"min" yaml:"min"`
}

// MarshalJSON renders the constraint as {"status":[...],"min":N}.
func (r RequiredWhen) MarshalJSON() ([]byte, error) {
	return json.Marshal(requiredWhenOrder{Status: r.Status, Min: r.Min})
}

// MarshalYAML renders the constraint with status before min, matching the JSON
// face. yaml.v3 does not consult json.Marshaler, so this is declared alongside.
func (r RequiredWhen) MarshalYAML() (any, error) {
	return requiredWhenOrder{Status: r.Status, Min: r.Min}, nil
}
