package template

import (
	"strings"
)

// slotMarker is the prefix of a slot line. A slot is a valid Obsidian callout —
// `> [!todo] <hint>` — so a rendered note reads cleanly in an editor while still
// carrying a machine-recognizable "fill this in" marker. (This deliberately
// differs from the playbook's `> [!todo: <hint>]`, which Obsidian renders
// broken; the Obsidian projection lands in M9a.)
const slotMarker = "> [!todo]"

// Slot is one authoring gap in a template or rendered body: a place a human or
// generator is expected to fill in, carrying an optional hint.
type Slot struct {
	// Hint is the guidance text after the marker, trimmed; it may be empty.
	Hint string `json:"hint" yaml:"hint"`
	// Line is the 1-based line number the slot appears on.
	Line int `json:"line" yaml:"line"`
}

// Slots scans body for slot markers and returns each as a [Slot]. It operates on
// plain text, so it works equally on a raw template or a rendered note.
func Slots(body string) []Slot {
	var slots []Slot
	for i, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, slotMarker) {
			continue
		}
		hint := strings.TrimSpace(strings.TrimPrefix(trimmed, slotMarker))
		slots = append(slots, Slot{Hint: hint, Line: i + 1})
	}
	return slots
}
