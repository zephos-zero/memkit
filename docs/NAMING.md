# memkit — the name decision

**Decision (M0, 2026-07-15): the product is `memkit`.** Chosen by the project owner over the
playbook shortlist after availability research. This fixes the module paths
(`github.com/zephos-zero/memkit/core[-cli|-mcp|-web]`), the three binary names (`memkit`,
`memkit-mcp`, `memkit-web`), the env-var prefix (`MEMKIT_*`), and the intended `.dev` domain.

## What the name has to carry
The product's two strongest ideas are **the reinforcing structure that makes plain notes
load-bearing** and **the typed relations as the connective tissue joining knowledge for
humans and agents**. The placeholder "rebar" carried the first idea but needed explaining
every time and was ungoogleable against construction-supply results.

## Landscape (agent-memory / knowledge-graph cluster, researched Jul 2026)
Three naming patterns dominate the winners:
1. **Latin / cognition-root coinage** — soft, brandable (Cognee, Letta, Graphlit).
2. **Short, punchy word** — Zep, Mori, Dify, Khoj, Hippo, Graft.
3. **Concept-mashup** — Graphiti, supermemory, codegraph.

Leaders name the *idea*, not the *storage*; literal-descriptive names get *found* but not
*remembered*.

## Shortlist availability checks (the decisive step)
The playbook led with Ligature → Cognate → Rivet and required collision checks on the top
names before wiring module paths. Those checks reordered the field — four of five shortlist
names have **in-niche** collisions:

| Name | Finding | Verdict |
|---|---|---|
| **Ligature** | Existing knowledge-representation toolkit already uses the name; `ligature.dev` taken; PyPI `ligature`. | In-domain collision — down. |
| **Rivet** | Funded AI-agent-infra company: `rivet.dev`, `@rivetkit/cli`, agentOS for coding agents. | Heavy in-niche collision — down. |
| **Weft** | `weftlabs/weft-cli` ("AI agents build software"), `weftcli.com`, more. | Heavy in-niche collision — down. |
| **Graft** | `AEndrix03/Graft` — "local-first semantic cache for AI agents … via MCP. No LLM calls" (nearly our pitch). | Heavy in-niche collision — down. |
| **Cognate** | `cognate.dev` appears free; low commercial collision. | Cleanest of the shortlist; only risk is phonetic proximity to **Cognee** (a direct competitor). |

Had the decision stayed inside the shortlist, **Cognate** was the recommendation.

## Why `memkit`
The owner chose `memkit` (also the build-workspace directory) instead of the shortlist.

- **Reads as "memory kit"** — instantly meaningful, pronounceable, `brew install`-friendly,
  CLI-friendly (`memkit link …`).
- **Availability:** same-name projects exist in *unrelated* ecosystems — a DMA game-hacking
  library (`0x01code/MemKit`), a .NET memory/interop library (`Decimation/Memkit`), and a
  sample distributed cache (`pandening/MemKit`) — but **none in the knowledge-graph /
  agent-memory niche**, and the collisions are in other languages/domains. The Go import
  path is org-scoped (`github.com/zephos-zero/memkit/core`) and therefore unambiguous.
- **Trade-off, recorded honestly:** by the landscape analysis above, `memkit` is a
  *descriptive* name (it names the "mem"/storage) rather than a vivid single-idea coinage, so
  it is more "found than remembered," and it is not collision-free across ecosystems. If
  brand distinctiveness later becomes a priority, **Cognate** remains the clean, available
  fallback. For now the owner's call stands.

## Threading
- Modules: `github.com/zephos-zero/memkit/core` (core), `…/memkit-cli`, `…/memkit-mcp`, `…/memkit-web`.
- Binaries: `memkit`, `memkit-mcp`, `memkit-web`.
- Env: `MEMKIT_STORE`, `MEMKIT_PACK` (and future `MEMKIT_*`).
- Domain: `memkit.dev` (registration to confirm).

## Sources
OSSInsight trending AI; ByteByteGo "Top AI GitHub Repositories 2026"; topoteretes/cognee;
"Agent Memory Frameworks Tested (Mem0/Zep/Letta/Cognee)"; rivet.dev; weftlabs/weft-cli;
AEndrix03/Graft; an existing `ligature.dev` knowledge-representation toolkit; GitHub search
for `memkit`.
