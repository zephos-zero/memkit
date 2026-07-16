# memkit — multi-module workspace tasks.
#
# Each face is its own Go module; commands loop over them so a single `make`
# target covers the whole workspace. Local dev resolves the go-boost sibling
# through go.work; released builds pin a published go-boost tag.

MODULES  := core memkit memkit-mcp memkit-web
# Each binary's directory is named after the binary it produces.
BINARIES := memkit memkit-mcp memkit-web
BIN := bin

.PHONY: all build test lint lint-core lint-no-utils fmt tidy release-check docs-serve clean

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

## tidy: go mod tidy per module (requires a published go-boost tag)
tidy:
	@for m in $(MODULES); do (cd $$m && go mod tidy); done

## release-check: validate the goreleaser config
release-check:
	goreleaser check

## docs-serve: run the Hugo docs site locally
docs-serve:
	cd docs && hugo server -D

## clean: remove build output
clean:
	rm -rf $(BIN)
