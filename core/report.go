package memkit

import (
	"fmt"
	"strings"
)

// LintReport is the pack-lint result every face renders — CLI, and later MCP and
// web. It lives in core, not in a binary, so the three faces cannot drift
// (R-FACES); it carries the health counts alongside the findings so the
// "36% dead edges → 0%" fix and the structural 0-desync invariant are visible.
type LintReport struct {
	Status       string    `json:"status" yaml:"status"`
	Types        int       `json:"types" yaml:"types"`
	Relations    int       `json:"relations" yaml:"relations"`
	LegalTriples int       `json:"legal_triples" yaml:"legal_triples"`
	Desynced     int       `json:"desynced" yaml:"desynced"`
	Findings     []Finding `json:"findings" yaml:"findings"`
}

// LintReport runs the linter and assembles the full report: the findings plus
// the pack's health counts.
func (p *Pack) LintReport() LintReport {
	findings := p.Lint()
	status := "ok"
	if len(findings) > 0 {
		status = "findings"
	}
	return LintReport{
		Status:       status,
		Types:        len(p.Types),
		Relations:    len(p.Relations()),
		LegalTriples: p.LegalTriples(),
		Desynced:     p.Desynced(),
		Findings:     findings,
	}
}

// HasErrors reports whether any finding is error-level. The CLI maps this to a
// non-zero exit so `pack lint` fails a broken pack.
func (r LintReport) HasErrors() bool {
	for _, f := range r.Findings {
		if f.Level == Error {
			return true
		}
	}
	return false
}

// RenderText renders the report for `-o text`, satisfying render.TextRenderer.
// A clean pack is one summary line; findings are listed beneath it.
func (r LintReport) RenderText() (string, error) {
	head := "PACK OK"
	if len(r.Findings) > 0 {
		head = "PACK FINDINGS"
	}
	summary := fmt.Sprintf("%s: %d types, %d relations, %d legal triples, %d findings, %d desynced",
		head, r.Types, r.Relations, r.LegalTriples, len(r.Findings), r.Desynced)
	if len(r.Findings) == 0 {
		return summary, nil
	}
	var b strings.Builder
	b.WriteString(summary)
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "\n  %-5s %-24s %s: %s", f.Level, f.Code, f.Subject, f.Message)
	}
	return b.String(), nil
}
