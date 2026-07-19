# memkit — multi-module workspace tasks.
#
# Each face is its own Go module; commands loop over them so a single `make`
# target covers the whole workspace. Local dev resolves the go-boost sibling
# through go.work; released builds pin a published go-boost tag.

MODULES  := core memkit memkit-mcp memkit-web
# Each binary's directory is named after the binary it produces.
BINARIES := memkit memkit-mcp memkit-web
BIN := bin

REPO_PATH := github.com/zephos-zero/memkit

.PHONY: all build test lint lint-core lint-no-utils fmt tidy generate generate-check gates release-check release release-verify publish docs-serve clean

all: build

## build: compile the three binaries into ./bin
build:
	@mkdir -p $(BIN)
	@for b in $(BINARIES); do (cd $$b && go build -o ../$(BIN)/$$b .) || exit 1; done

## test: race-enabled tests across every module
test:
	@for m in $(MODULES); do echo "== test $$m =="; (cd $$m && go test -race ./...) || exit 1; done

## lint: base linters per module, plus the R-CORE and R-BOOST gates
lint:
	@for m in $(MODULES); do echo "== lint $$m =="; (cd $$m && golangci-lint run ./...) || exit 1; done
	@$(MAKE) lint-core
	@$(MAKE) lint-no-utils

## lint-core: R-CORE — the core library imports no CLI/web/MCP/LLM framework
lint-core:
	@echo "== R-CORE depguard =="
	cd core && golangci-lint run -c ../.golangci-core.yml ./...

## lint-no-utils: R-BOOST — no local utils/helpers packages (contribute to go-boost)
lint-no-utils:
	@echo "== R-BOOST: no local utility packages =="
	@if find $(MODULES) -type d \( -name utils -o -name util -o -name helpers -o -name common -o -name misc \) 2>/dev/null | grep .; then \
		echo "R-BOOST violation: local utility package found — contribute it to go-boost instead"; exit 1; \
	fi

## fmt: apply gofumpt + goimports across every module
fmt:
	@for m in $(MODULES); do (cd $$m && golangci-lint fmt ./...); done

## tidy: go mod tidy per module (requires a published go-boost tag — tidy ignores go.work)
tidy:
	@for m in $(MODULES); do (cd $$m && go mod tidy); done

## generate: regenerate Go types from JSON Schemas (generator version is pinned in the //go:generate line)
generate:
	@cd core && go generate ./...

## generate-check: fail if regenerating changes committed output — the schema-first staleness gate
generate-check: generate
	@git diff --exit-code -- '*.gen.go' \
		|| { echo "generated code is stale — run 'make generate' and commit the result"; exit 1; }

## gates: the release invariants CI enforces — run them before you push, not after
gates:
	@fail=0; \
	echo "== R-TAGPATH: a module's path is its repo path + directory =="; \
	for m in $(MODULES); do \
		want="$(REPO_PATH)/$$m"; \
		got=$$(sed -n 's/^module //p' $$m/go.mod | tr -d '[:space:]'); \
		if [ "$$want" != "$$got" ]; then \
			echo "  FAIL $$m/go.mod declares '$$got', expected '$$want' (its tag must be $$m/vX.Y.Z)"; fail=1; \
		else echo "  ok   $$m -> $$got"; fi; \
	done; \
	echo "== R-NOREPLACE: no committed replace (it breaks 'go install pkg@version') =="; \
	if grep -rnE '^[[:space:]]*replace[[:space:]]' --include=go.mod . ; then \
		echo "  FAIL — use go.work for local dev"; fail=1; \
	else echo "  ok   no replace directives"; fi; \
	exit $$fail

## release-check: the gates plus the goreleaser config
release-check: gates
	goreleaser check

## release: CUT a lockstep release, locally — make release VERSION=v0.2.0 [DRY=--dry-run]
## (the "Cut release" GitHub Action runs this + release-verify + publish for you
## in one workflow_dispatch run — CR-027. Use this target to rehearse offline
## or when CI is unavailable.)
release:
	@test -n "$(VERSION)" || { echo "usage: make release VERSION=vX.Y.Z [DRY=--dry-run]"; exit 1; }
	./scripts/release.sh $(VERSION) $(DRY)

## release-verify: prove a cut is valid — local, no network, no remote needed
release-verify:
	./scripts/verify-release.sh $(VERSION)

## publish: push a cut to the remote — IRREVERSIBLE — make publish VERSION=v0.2.0 [DRY=--dry-run]
## (the "Cut release" GitHub Action does this too, immediately after release +
## release-verify pass, in the same run — CR-027.)
publish:
	@test -n "$(VERSION)" || { echo "usage: make publish VERSION=vX.Y.Z [DRY=--dry-run]"; exit 1; }
	./scripts/publish.sh $(VERSION) $(DRY)

## docs-serve: run the Hugo docs site locally
docs-serve:
	cd docs && hugo server -D

## clean: remove build output
clean:
	rm -rf $(BIN)
