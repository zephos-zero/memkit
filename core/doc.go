// Package memkit is the core library of memkit: a schema-first, typed
// knowledge-graph model with a canonical note store, a linter, and query
// surfaces. It imports no CLI, web, MCP, or LLM framework — those live in the
// separate binary modules that depend on it — so the core stays the single
// place canonical knowledge is defined and the single path through which it is
// mutated.
//
// The core takes already-resolved locations (a store directory, a pack
// directory) as arguments; deciding *where* those come from — flags, env, config
// files, XDG defaults — is a binary concern, not a library one. The model,
// store, service, linter, units, and views arrive in later milestones; at M0
// the core is the wired-but-empty module skeleton.
package memkit
