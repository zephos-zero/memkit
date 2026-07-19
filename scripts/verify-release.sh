#!/usr/bin/env bash
#
# Verify a CUT release — locally, with no network and no remote.
#
# Cutting a release and publishing it are two different acts:
#
#   CUT      local. changelog batched, requires pinned, release commit,
#            annotated tags all on that one commit. Closes a milestone.
#            Reversible: a local tag is free to fix.
#            Proven by THIS script.
#
#   PUBLISH  remote. push -> CI -> GitHub release. Independent, whenever.
#            Irreversible: proxy.golang.org caches a version forever.
#            Proven by a clean-clone `go install ...@vX.Y.Z` (see release.yml).
#
# The reason this script can exist at all: EVERY defect in M0's fake release was
# detectable without a network. Unfetchable module paths, tags pointing at the
# docs commit instead of the release, lightweight tags, an empty changelog — all
# local. Being unpushed was never the lie; claiming ✅ Closed over a broken cut
# was. So a milestone closes on the cut, and this is what makes that claim true.
#
# Each check below maps to a real M0 defect. If you are tempted to weaken one,
# read the failure it prevents first.
#
# The cut is defined by the flat vX.Y.Z tag, NOT by HEAD. Every close adds a
# board-close commit on top of the `🚀 release:` commit — the Releases table can
# only record a cut once it exists — so HEAD is one commit past the release the
# instant a milestone closes. This script therefore resolves the release commit
# from the flat tag and checks everything against THAT (and reads the changelog
# and go.mods from the tagged tree), so a cut re-verifies from anywhere, however
# far main has moved. Verifying against HEAD would report a valid cut as broken.
#
# CR-027: this script is also called directly from the "Cut release" GitHub
# Action (.github/workflows/cut-release.yml), between the release commit being
# created and anything being pushed. Its offline-ness is exactly why it can run
# there: no remote or network access needed.
#
# Usage: scripts/verify-release.sh [vX.Y.Z]
#   with an explicit version: verifies that cut wherever HEAD currently is.
#   with no argument:         defaults to the flat vX.Y.Z tag pointing at HEAD
#                             (the convenience form right after `make release`).

set -uo pipefail

REPO_PATH="github.com/zephos-zero/memkit"
MODULES=(core memkit memkit-mcp memkit-web)
FAIL=0

cd "$(git rev-parse --show-toplevel)"

ok()   { printf '  ok    %s\n' "$*"; }
bad()  { printf '  FAIL  %s\n' "$*"; FAIL=1; }

VERSION="${1:-}"
if [ -z "$VERSION" ]; then
  VERSION="$(git tag -l 'v*' --points-at HEAD | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+' | head -1)"
fi

# The flat tag IS the cut; the release commit is whatever it points at, not HEAD.
echo "==> 1. the flat release tag exists"
if [ -z "$VERSION" ]; then
  bad "no flat vX.Y.Z tag at HEAD — pass the version explicitly: verify-release.sh vX.Y.Z"
  echo; echo "verify-release: FAILED"; exit 1
fi
if ! git rev-parse -q --verify "refs/tags/${VERSION}" >/dev/null; then
  bad "no flat tag ${VERSION} — nothing was cut under that name"
  echo; echo "verify-release: FAILED"; exit 1
fi
release_sha="$(git rev-parse "${VERSION}^{commit}")"
ok "flat tag ${VERSION} at $(git rev-parse --short "$release_sha") (the release commit)"

# M0 shipped four tags pointing at the milestone-close DOCS commit rather than
# the release commit. Everything looked fine in `git tag -l`.
echo "==> 2. every module tag points at the release commit"
for m in "${MODULES[@]}"; do
  t="${m}/${VERSION}"
  if ! git rev-parse -q --verify "refs/tags/${t}" >/dev/null; then
    bad "${t} does not exist"
  elif [ "$(git rev-parse "${t}^{commit}")" != "$release_sha" ]; then
    bad "${t} points at $(git rev-parse --short "${t}^{commit}"), not the release commit $(git rev-parse --short "$release_sha")"
  else
    ok "${t}"
  fi
done

# M0's tags were lightweight: no tagger, no date, no message.
echo "==> 3. every tag is annotated"
for t in "$VERSION" "${MODULES[@]/%//$VERSION}"; do
  git rev-parse -q --verify "refs/tags/${t}" >/dev/null || continue
  if [ "$(git cat-file -t "$t")" = "tag" ]; then ok "${t} annotated"
  else bad "${t} is LIGHTWEIGHT — re-cut with git tag -a"; fi
done

# R-LOCKSTEP: one version across the set. A stray tag at another version pointing
# at the same release commit means the modules have silently drifted apart.
echo "==> 4. no module tag at another version points here"
for m in "${MODULES[@]}"; do
  others="$(git tag -l "${m}/v*" --points-at "$release_sha" | grep -v "^${m}/${VERSION}$" || true)"
  [ -z "$others" ] && ok "${m}: only ${VERSION}" || bad "${m}: also tagged $(echo "$others" | tr '\n' ' ')— lockstep violated"
done

# `memkit/v0.1.0` was tagged over a changelog containing only a header. Read the
# changelog AT THE TAG, not the working tree — a later version's section must not
# mask an empty one in the cut being verified.
echo "==> 5. the changelog documents this version"
changelog="$(git show "${VERSION}:CHANGELOG.md" 2>/dev/null)"
if [ -z "$changelog" ]; then
  bad "CHANGELOG.md is missing at ${VERSION}"
elif ! grep -qF "## ${VERSION}" <<<"$changelog"; then
  bad "CHANGELOG.md at ${VERSION} has no '## ${VERSION}' section"
else
  entries="$(awk -v v="## ${VERSION}" '$0 ~ v {f=1; next} /^## /{f=0} f && /^\* /' <<<"$changelog" | wc -l)"
  [ "$entries" -gt 0 ] && ok "${VERSION}: ${entries} entr$([ "$entries" -eq 1 ] && echo y || echo ies)" \
                       || bad "the '## ${VERSION}' section is empty"
fi

# R-TAGPATH / R-NOREPLACE. The CR-009 bug: a module path that names a directory
# which does not exist is unfetchable, and has NO local symptom — it builds,
# tests and lints green. Read AT THE TAG so the verdict is about the cut, not
# whatever the working tree has drifted to since.
echo "==> 6. module paths and replace directives"
for m in "${MODULES[@]}"; do
  want="${REPO_PATH}/${m}"
  got="$(git show "${VERSION}:${m}/go.mod" 2>/dev/null | sed -n 's/^module //p' | tr -d '[:space:]')"
  [ "$want" = "$got" ] && ok "${m} -> ${got}" \
                       || bad "${m}/go.mod declares '${got}', expected '${want}' (tag would be ${m}/vX.Y.Z)"
done
if git grep -qE '^[[:space:]]*replace[[:space:]]' "$VERSION" -- '*go.mod'; then
  bad "a releasable go.mod contains a replace (breaks 'go install pkg@version') — use go.work"
else
  ok "no committed replace directives"
fi

echo
if [ "$FAIL" -eq 0 ]; then
  cat <<EOF
verify-release: PASSED — ${VERSION} is a valid CUT.

  This is NOT a published release. It is local, and still free to fix.
  Record it as cut, never as published (R-LEDGER-006).

  To publish when ready:  make publish VERSION=${VERSION}
EOF
else
  echo "verify-release: FAILED — ${VERSION} is not a valid cut. Fix it before it is published;"
  echo "                once a version is fetched from a remote it is immutable forever."
fi
exit "$FAIL"
