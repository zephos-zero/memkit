#!/usr/bin/env bash
#
# PUBLISH a cut release. This is the irreversible half.
#
# Once a version is fetched, proxy.golang.org and sum.golang.org cache it
# permanently. Re-pointing a published tag hands every existing consumer an
# unfixable checksum mismatch. There is no undo: to correct a bad release you
# publish the next one and `retract` the bad one.
#
# So everything that can be checked is checked here, before the push.
#
# CR-027: the primary caller of this script is now the "Cut release" GitHub
# Action (.github/workflows/cut-release.yml), which runs scripts/release.sh
# then scripts/verify-release.sh then this script, in that order, in one
# workflow_dispatch job. This script is unchanged by that - it still runs
# every one of the checks below before it pushes anything - so it remains
# exactly as useful for a human publishing a local cut by hand.
#
# Usage: scripts/publish.sh vX.Y.Z [--dry-run]

set -euo pipefail

VERSION="${1:-}"
DRY_RUN="${2:-}"
REPO_PATH="github.com/zephos-zero/memkit"
MODULES=(core memkit memkit-mcp memkit-web)
# Dependencies that must already be published: our go.mod requires them, so
# publishing ahead of them ships a version nobody can build.
DEPS=(github.com/zephos-zero/go-boost)

die() { echo "error: $*" >&2; exit 1; }
run() { if [ "$DRY_RUN" = "--dry-run" ]; then echo "  [dry-run] $*"; else eval "$@"; fi; }

[ -n "$VERSION" ] || die "usage: $0 vX.Y.Z [--dry-run]"
cd "$(git rev-parse --show-toplevel)"

echo "==> the cut must be valid before it becomes permanent"
./scripts/verify-release.sh "$VERSION" >/dev/null 2>&1 \
  || die "verify-release failed for ${VERSION}. Run: make release-verify VERSION=${VERSION}"
echo "  ok: ${VERSION} is a valid cut"

echo "==> a remote must exist"
git remote get-url origin >/dev/null 2>&1 \
  || die "no 'origin' remote. Publishing needs one; the cut is already valid and can wait."
echo "  ok: origin -> $(git remote get-url origin)"

echo "==> the tag must be reachable from main"
git merge-base --is-ancestor "${VERSION}^{commit}" main \
  || die "${VERSION} is not an ancestor of main. Merge before publishing — M0 published tags that were unreachable from main."
echo "  ok: ${VERSION} is on main"

# Publishing before a dependency is published ships a version that cannot build.
echo "==> every dependency must already be published"
for dep in "${DEPS[@]}"; do
  want="$(grep -rhoE "${dep} v[0-9][^[:space:]]*" --include=go.mod . | awk '{print $2}' | sort -u | head -1)"
  [ -n "$want" ] || { echo "  skip: ${dep} not required"; continue; }
  if [ "$DRY_RUN" = "--dry-run" ]; then
    echo "  [dry-run] would check ${dep}@${want} on the module proxy"
    continue
  fi
  code="$(curl -s -o /dev/null -w '%{http_code}' "https://proxy.golang.org/${dep}/@v/${want}.info" || echo 000)"
  [ "$code" = "200" ] || die "${dep}@${want} is NOT published (proxy said ${code}). Publish it first, or ${VERSION} ships unbuildable."
  echo "  ok: ${dep}@${want} is published"
done

echo "==> no go.work may influence the published build"
[ -z "$(go env GOWORK)" ] || echo "  note: GOWORK is set locally; CI publishes without it (release.yml builds with no workspace)"

echo "==> push"
run "git push origin main"
run "git push origin $VERSION $(printf '%s/'"${VERSION}"' ' "${MODULES[@]}")"

cat <<EOF

==> published ${VERSION}
    The flat tag triggers goreleaser -> one GitHub release (binaries + source).
    CI then verifies it resolves from a clean clone.

    Confirm yourself:
      cd \$(mktemp -d) && go install ${REPO_PATH}/memkit@${VERSION} && memkit version

    ${VERSION} is now permanent. Record it as published in milestone.md's Releases table.
EOF
