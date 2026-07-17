// Package memkit is the core library of memkit: a schema-first, typed
// knowledge-graph model with a canonical note store, a linter, and query
// surfaces. It imports no CLI, web, MCP, or LLM framework — those live in the
// separate binary modules that depend on it — so the core stays the single
// place canonical knowledge is defined and the single path through which it is
// mutated.
//
// The core takes already-resolved locations (a store directory, a pack
// directory) as arguments; deciding *where* those come from — flags, env, config
// files, XDG defaults — is a binary concern, not a library one.
//
// As of M1 the core owns the pack: a schema-first, typed knowledge model. A
// [Pack] loads and validates itself against an embedded JSON Schema (the Go
// types are generated from it), exposes a typed query surface (ValidateTriple,
// Inverse, EdgesFor, Profile), and lints itself through a rule registry. Its
// headline invariant is single-declaration edges — each directed [EdgeRule] is
// declared once and both directions are derived, so a desynced (one-directional)
// edge is impossible to express. The store, service, units, and views arrive in
// later milestones.
package memkit
