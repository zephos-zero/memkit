---
name: architecture
description: Software architecture patterns, principles, and best practices
phase: [design]
allowed-tools: Read, Write, Glob, Grep, Bash
user-invocable: true
context: inject
category: skill
metadata:
  mcpmarket-version: 1.0.0
---
# Architecture Skills

## Overview

This module covers fundamental and advanced architecture concepts
applicable across all technology stacks.

## Categories

### Principles
Core software design principles that guide architectural decisions.
- SOLID Principles
- DRY, KISS, YAGNI
- Separation of Concerns
- Dependency Inversion

### Patterns
High-level architecture patterns for organizing systems.
- Clean Architecture
- Hexagonal Architecture
- Layered Architecture
- Domain-Driven Design
- CQRS & Event Sourcing
- Microservices

### Design Patterns
Reusable solutions to common design problems.
- Creational: Factory, Builder, Singleton, DI
- Structural: Adapter, Decorator, Facade, Repository
- Behavioral: Strategy, Observer, Command, State Machine

### Distributed Systems
Patterns for building distributed applications.
- Service Communication
- Data Consistency
- Resilience Patterns
- Event-Driven Architecture

### Decision Making
Tools and frameworks for architectural decisions.
- Architecture Decision Records (ADR)
- Trade-off Analysis
- Documentation Best Practices

## When to Use

- Starting new projects
- Refactoring legacy systems
- Making architecture decisions
- Code review and design discussions
- Team knowledge sharing

## Choosing a Skill — Guidance, Not a Decision Tree

Work from the biggest boxes down. Architecture questions nest: a service boundary sits above a pattern, which sits above a principle. Start at the altitude of the question you are actually answering, then pull in the layers beneath it as they get concrete. Each file's `description` says what it covers and when to skip it — read those first; they route faster than this table.

| If the question is about… | Start in… | and usually also read… |
|---|---|---|
| Where the boundaries are, and whether to split at all | `patterns/` (microservices, DDD, clean/hexagonal/layered) | `decision-making/` (trade-offs, ADR) |
| How independent services talk and survive each other's failure | `distributed-systems/` | `patterns/microservices.md` |
| How one component is built or wired inside a boundary | `design-patterns/` | `principles/` |
| Why one design beats another, and recording it | `decision-making/` | the pattern you are weighing |
| A smell you can name but not yet fix (one type doing too much, a growing switch) | `principles/` | the matching `design-patterns/` file |

Three habits keep this from hardening into a checklist:

- **Overlap is the design, not a defect.** A microservices decision pulls in `distributed-systems/` and `decision-making/`; a DDD model pulls in `principles/` and several `design-patterns/`. When two files look relevant, read both — an extra file costs a minute; the pattern you skipped costs a redesign.
- **Don't apply a pattern because it has a name.** These are stack-agnostic patterns illustrated in Go, and Go often collapses a whole GoF pattern into a function value or a small interface (Strategy, Factory, Decorator). Read a pattern for the *force* it resolves, not for its class diagram.
- **Go idiom wins where they touch.** Before turning any pattern here into Go, read *Relationship to `code-quality`* below — two files (`layered-architecture.md`, `repository.md`) carry ⚠️ notes because their canonical form is wrong in Go.

## Directory Structure

```
skills/architecture/
├── _index.md
├── principles/
│   ├── solid.md
│   ├── dry-kiss-yagni.md
│   ├── separation-of-concerns.md
│   └── dependency-inversion.md
├── patterns/
│   ├── clean-architecture.md
│   ├── hexagonal-architecture.md
│   ├── layered-architecture.md
│   ├── domain-driven-design.md
│   ├── cqrs-event-sourcing.md
│   └── microservices.md
├── design-patterns/
│   ├── creational/
│   ├── structural/
│   └── behavioral/
├── distributed-systems/
└── decision-making/
```

## Relationship to `code-quality` (Go) — Read This First

These two skill sets are used together by the architect, and they can appear to disagree. The line between them is the **package boundary**:

> **`architecture/` — what are the boxes, and how do they talk.** *(above the package boundary)*
> Bounded contexts, service boundaries, dependency direction, distributed-systems patterns, consistency, resilience, ADRs, trade-off analysis.
>
> **`code-quality/` — what goes inside a box, in Go.** *(at and below the package boundary)*
> Package naming and layout, interfaces, errors, concurrency, types, testing, naming.

**Precedence: where they overlap, `code-quality` wins.** It is Go-specific; this set is stack-agnostic design advice that happens to be illustrated in Go. A pattern that is correct in Java or C# is not automatically correct in Go, and applying one anyway produces Java-flavored Go.

Two files in this set carry ⚠️ notes where they collide with Go idiom:

| File | Conflict |
|------|----------|
| [patterns/layered-architecture.md](patterns/layered-architecture.md) | Its `presentation`/`business`/`data` packages are **construct names**. Go organizes packages by **domain**. The dependency *rule* transfers; the *layout* does not. |
| [design-patterns/structural/repository.md](design-patterns/structural/repository.md) | Its 6-method, producer-declared `UserRepository` is **interface pollution** (`code-smells.md` #2). In Go: export a concrete `Store`; let the **consumer** declare the tiny interface it needs. |

The rest of this set is already Go-aware and consistent with `code-quality` — notably `hexagonal-architecture.md` ("the core defines ports as interfaces") and `dependency-inversion.md` ("the high-level package **defines** the interface it needs"), which state the consumer-declares-interfaces rule correctly.

Before applying any pattern here to Go, check it against `code-quality`'s
[**"What Doesn't Transfer to Go"**](../code-quality/practices/clean-code-principles.md) table.
