#!/usr/bin/env bash
#
# Cut a memkit release.
#
# memkit is released in LOCKSTEP (R-LOCKSTEP): every module carries the same
# version and every tag is cut from the same commit. That is not a stylistic
# choice — it buys two concrete things:
#
#   1. It removes the multi-module chicken-and-egg. A binary module must
#      `require` the core module at a version that does not exist until the
#      commit is tagged. Because we tag `core/vX.Y.Z` and `memkit/vX.Y.Z` on the
#      SAME commit, `require .../core vX.Y.Z` is self-consistent the moment both
#      tags land. No pseudo-versions, no two-phase release.
#   2. It keeps goreleaser free. Per-module tag prefixes need GoReleaser Pro
#      (`monorepo.tag_prefix`); one flat tag drives one OSS goreleaser run that
#      builds all three binaries into a single GitHub release.
#
# The per-module `<dir>/vX.Y.Z` tags exist purely so the Go toolchain can resolve
# each module. goreleaser never parses them.
#
# CR-027: the primary caller of this script is now the "Cut release" GitHub
# Action (.github/workflows/cut-release.yml), which runs this then
# scripts/verify-release.sh then scripts/publish.sh in one workflow_dispatch
# job. This script is unchanged by that — it still only commits and tags
# locally and never pushes — so it remains exactly as useful for a human
# rehearsing a cut offline, or cutting without CI at all.
#
# Usage: scripts/release.sh v0.2.0 [--dry-run]

set -euo pipefail

VERSION="${1:-}"
DRY_RUN="${2:-}"
REPO_PATH="github.com/zephos-zero/memkit"
CORE_MODULE="${REPO_PATH}/core"
# Every releasable module directory. The tag prefix IS the directory (R-TAGPATH).
MODULES=(core memkit memkit-mcp memkit-web)

die() { echo "error: $*" >&2; exit 1; }
run() { if [ "$DRY_RUN" = "--dry-run" ]; then echo "  [dry-run] $*"; else eval "$@"; fi; }

[ -n "$VERSION" ] || die "usage: $0 vX.Y.Z [--dry-run]"
[[ "$VERSION" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || die "version must be semver with a leading v, got: $VERSION"
cd "$(git rev-parse --show-toplevel)"

command -v changie >/dev/null || die "changie not installed: go install github.com/miniscruff/changie@latest"

# --- preflight: never cut a release from a tree that is already broken --------

echo "==> preflight"
[ -z "$(git status --porcelain)" ] || die "working tree is dirty; commit or stash first"

for t in "$VERSION" "${MODULES[@]/%//$VERSION}"; do
  ! git rev-parse -q --verify "refs/tags/$t" >/dev/null || die "tag already exists: $t"
done

# R-NOREPLACE. A committed replace makes `go install pkg@version` fail outright:
# the toolchain refuses a go.mod carrying directives that would make it resolve
# differently as a dependency than as the main module. go.work is how we develop.
if grep -rnE '^[[:space:]]*replace[[:space:]]' --include=go.mod . ; then
  die "a releasable go.mod contains a replace directive (R-NOREPLACE); use go.work for local dev"
fi

# R-TAGPATH. A module whose path is not repo-path + directory is unfetchable,
# and looks completely fine locally. This is what shipped in M0.
for m in "${MODULES[@]}"; do
  want="${REPO_PATH}/${m}"
  got="$(sed -n 's/^module //p' "${m}/go.mod" | tr -d '[:space:]')"
  [ "$want" = "$got" ] || die "R-TAGPATH: ${m}/go.mod declares '${got}', expected '${want}'"
done
echo "  ok: clean tree, tags free, no replace, module paths match directories"

# --- changelog ---------------------------------------------------------------

echo "==> changelog"
run "changie batch '$VERSION'"
run "changie merge"

# --- pin the intra-repo requires --------------------------------------------
#
# Rewrite any binary module's require of the core module to the version we are
# about to tag. Safe precisely because the core tag lands on this same commit.

echo "==> pinning ${CORE_MODULE} -> ${VERSION}"
for m in "${MODULES[@]}"; do
  [ "$m" = "core" ] && continue
  if grep -q "$CORE_MODULE" "${m}/go.mod" 2>/dev/null; then
    run "perl -i -pe 's{(${CORE_MODULE}\s+)v[0-9][^\s/]*}{\${1}${VERSION}}' '${m}/go.mod'"
    echo "  pinned in ${m}/go.mod"
  else
    echo "  ${m}: does not require core yet — nothing to pin"
  fi
done

# --- commit and tag ----------------------------------------------------------

echo "==> release commit"
run "git add CHANGELOG.md .changie $(printf '%s/go.mod ' "${MODULES[@]}")"
run "git commit -m '🚀 release: ${VERSION}'"

echo "==> tags (annotated, all on the release commit)"
# The flat tag drives goreleaser and names the GitHub release. The prefixed tags
# are what `go get`/`go install` resolve.
run "git tag -a '$VERSION' -m '$VERSION'"
for m in "${MODULES[@]}"; do
  run "git tag -a '${m}/${VERSION}' -m '${m}/${VERSION}'"
done

cat <<EOF

==> cut ${VERSION}
    tags: ${VERSION} $(printf '%s/'"${VERSION}"' ' "${MODULES[@]}")

    This local cut is NOT pushed. Prove it first:
      make release-verify VERSION=${VERSION}

    Then publish it (irreversible - see scripts/publish.sh):
      make publish VERSION=${VERSION}

    (Normally the "Cut release" GitHub Action does all of the above for you in
    one deliberate, human-triggered run - see .github/workflows/cut-release.yml.
    Use this local path to rehearse offline or when CI is unavailable.)
EOF
