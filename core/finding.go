package memkit

import "fmt"

// Level is the severity of a [Finding]. It is an engine enum — memkit-invented,
// closed, safe to switch on — so unlike pack vocabulary it has named constants.
// Errors sort before warnings.
type Level int

const (
	// Error is a finding that makes the pack invalid; it fails `pack lint`.
	Error Level = iota
	// Warn is an advisory finding that does not by itself fail linting.
	Warn
)

// levelNames is the single source of truth for a Level's wire spelling.
var levelNames = [...]string{Error: "error", Warn: "warn"} //nolint:gochecknoglobals // immutable lookup table backing Level.String

// String returns the wire spelling of the level ("error", "warn").
func (l Level) String() string {
	if int(l) >= 0 && int(l) < len(levelNames) {
		return levelNames[l]
	}
	return fmt.Sprintf("Level(%d)", int(l))
}

// MarshalText encodes the level as its wire spelling, so JSON output carries
// "error"/"warn" rather than an integer.
func (l Level) MarshalText() ([]byte, error) {
	return []byte(l.String()), nil
}

// MarshalYAML encodes the level as its wire spelling for YAML output. yaml.v3
// does not consult TextMarshaler, so this is declared alongside MarshalText.
func (l Level) MarshalYAML() (any, error) {
	return l.String(), nil
}

// FindingCode is the stable, machine-readable identifier of a lint rule's
// finding. It is a typed value, not a scattered string literal (R-NOSTRINGKEY):
// every code a rule can emit is a named constant below.
type FindingCode string

// The finding codes a lint rule can emit, one per rule in lint_rules.go.
const (
	CodeDanglingType      FindingCode = "dangling_type"
	CodeUnknownRelation   FindingCode = "unknown_relation"
	CodeUnknownLayer      FindingCode = "unknown_layer"
	CodeUnknownStatus     FindingCode = "unknown_status"
	CodeLayerFlow         FindingCode = "layer_flow_violation"
	CodeMissingPartial    FindingCode = "missing_partial"
	CodeUnconnectable     FindingCode = "unconnectable_type"
	CodeInverseConflict   FindingCode = "inverse_conflict"
	CodeRelationCollision FindingCode = "relation_collision"
	CodeAsymmetricSelf    FindingCode = "asymmetric_self_inverse"
	CodeDuplicateID       FindingCode = "duplicate_id"
	CodeDirectoryCollide  FindingCode = "directory_collision"
)

// Finding is one pack lint result: structured data, not a printed string, so
// every face can render it consistently (CR-008, R-FACES). Subject names the
// element the finding is about (a type id, relation, layer, …).
type Finding struct {
	Level   Level       `json:"level" yaml:"level"`
	Code    FindingCode `json:"code" yaml:"code"`
	Subject string      `json:"subject" yaml:"subject"`
	Message string      `json:"message" yaml:"message"`
}

// finding builds a Finding; a small internal constructor keeps rule code terse.
func finding(level Level, code FindingCode, subject, message string) Finding {
	return Finding{Level: level, Code: code, Subject: subject, Message: message}
}
