#!/usr/bin/env bash
# Contract 0.15 derived-exports gate (no Dagger), run against a monorepo commit.
#
# It builds the 0.15 binary itself from WORKBENCH_GO, which must be a clean
# checkout, and records that checkout's HEAD and `go version -m`. On a scratch
# clone of the monorepo at <commit>:
#   R14  released 0.14.0 binary, 0.14 declaration (published URIs)  -> tree T14
#   R15a 0.15 binary, the same 0.14 declaration                     -> must equal T14
#   R15b 0.15 binary, 0.15 declaration, explicit exports            -> must equal T14
#   dump the 0.15 rule's derived exports for every package (TestDerivedExportsDump)
#        and require the conforming set to equal the independent re-implementation's
#   R15c 0.15 binary, 0.15 declaration, DerivedExports for every conforming package
#                                                                   -> must equal T14
# After every setup, setup --check must exit 0 (a fixed point).
# Every comparison is of the projected tree (all files except the declaration
# inputs). The script exits non-zero on any failed step. One setup runs at a time.
#
# usage: WORKBENCH14=<released 0.14.0 bin/workbench> WORKBENCH_GO=<clean workbench-go checkout> \
#        TYPESCRIPT_FROM=<dir resolving typescript 5.9.3> [CENSUS=<rule-deviations.json>] \
#        [WORKBENCH=<installed release binary>] [CONTRACT_BASE_015=<0.15 contract base>] \
#        run-gate.sh <monorepo clone> <full commit sha> <out-dir>
# WORKBENCH replaces the source build with an installed release, which must
# report WORKBENCH_GO's HEAD as its revision. CONTRACT_BASE_015 defaults to the
# binary's local 0.15.0 contract; set it to the published package base,
# package://github.com/phosphorco/workbench-go/releases/download/0.15.0/workbench@0.15.0#/,
# to gate a release through its published contracts (including InPlaceSubject).
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
monorepo="$1"; commit="$2"; out="$3"
wb14="${WORKBENCH14:?}"; workbench_go="${WORKBENCH_GO:?}"; typescript_from="${TYPESCRIPT_FROM:?}"
if [ -n "$(git -C "$workbench_go" status --porcelain)" ]; then
  echo "refusing: $workbench_go has uncommitted changes" >&2
  git -C "$workbench_go" status --short >&2
  exit 1
fi
scratch="$(mktemp -d /tmp/wb-gate015.XXXXXX)"; repo="$scratch/repo"; wb="$scratch/workbench"
mkdir -p "$out"; : >"$out/verdict.txt"; : >"$out/trees.txt"
fail() { echo "FAIL: $*" | tee -a "$out/verdict.txt"; exit 1; }

head="$(git -C "$workbench_go" rev-parse HEAD)"
contract015="${CONTRACT_BASE_015:-workbench-contract:/0.15.0/}"
if [ -n "${WORKBENCH:-}" ]; then
  wb="$WORKBENCH"
  "$wb" version | tee "$out/workbench-version.txt"
  grep -q "($head)" "$out/workbench-version.txt" || fail "installed binary does not report revision $head"
else
  (cd "$workbench_go" && go build -o "$wb" ./cmd/workbench)
  go version -m "$wb" >"$out/workbench-go-version-m.txt"
  grep -q "vcs.revision=$head" "$out/workbench-go-version-m.txt" || fail "binary revision is not $head"
  grep -q "vcs.modified=false" "$out/workbench-go-version-m.txt" || fail "binary was built from a modified tree"
fi
{
  echo "workbench-go HEAD $head"
  echo "workbench 0.15 binary $wb $(sha256sum "$(readlink -f "$wb")" | cut -d' ' -f1)"
  echo "0.15 contract base $contract015"
  echo "workbench 0.14.0 $("$wb14" version) $(sha256sum "$(readlink -f "$wb14")" | cut -d' ' -f1)"
  echo "go $(go env GOVERSION); bun $(bun --version); pkl $(pkl --version 2>/dev/null | head -1)"
} | tee "$out/provenance.txt"

git clone -q --no-checkout "$monorepo" "$repo"
git -C "$repo" fetch -q "$monorepo" "$commit"
git -C "$repo" checkout -q --detach FETCH_HEAD
git -C "$repo" remote set-url origin https://github.com/phosphorco/monorepo
echo "monorepo $(git -C "$repo" rev-parse HEAD)" | tee -a "$out/provenance.txt"

derive() { # <name> [env...]
  local name="$1"; shift
  env "$@" TYPESCRIPT_FROM="$typescript_from" bun "$here/derive-declaration.mts" "$repo" "$out/$name" >"$out/$name.derive.log"
}
reset_repo() { git -C "$repo" reset -q --hard HEAD; git -C "$repo" clean -fdq; }
install_declaration() { # <name>
  cp "$out/$1/workbench.pkl" "$out/$1/workbench-subject.pkl" "$repo/"
  mkdir -p "$repo/.workbench" && cp "$out/$1/circular-edges.json" "$repo/.workbench/"
}
projected_tree() {
  git -C "$repo" add -A -- . ':!workbench.pkl' ':!workbench-subject.pkl' ':!.workbench'
  git -C "$repo" write-tree
}
run() { # <label> <binary> <declaration>
  local label="$1" binary="$2" declaration="$3" start=$SECONDS tree
  reset_repo; install_declaration "$declaration"
  (cd "$repo" && "$binary" setup) >"$out/$label.setup.log" 2>&1 || { tail -20 "$out/$label.setup.log"; fail "$label setup"; }
  (cd "$repo" && "$binary" setup --check --json) >"$out/$label.check-after.json" || fail "$label setup --check after setup is not a fixed point"
  tree="$(projected_tree)"
  echo "$label tree $tree, $(jq .ownedFiles "$out/$label.check-after.json") owned files, --check fixed point ($((SECONDS - start))s)" | tee -a "$out/trees.txt"
  echo "$tree" >"$out/$label.tree"
}
same() { # <label> <reference-label>
  if [ "$(cat "$out/$1.tree")" = "$(cat "$out/$2.tree")" ]; then
    echo "$1 == $2: byte-identical" | tee -a "$out/verdict.txt"
  else
    git -C "$repo" diff-tree -r --stat "$(cat "$out/$2.tree")" "$(cat "$out/$1.tree")" | tail -40 | tee "$out/$1-vs-$2.stat"
    fail "$1 != $2"
  fi
}

derive decl14 CONTRACT_BASE="package://github.com/phosphorco/workbench-go/releases/download/0.14.0/workbench@0.14.0#/"
derive decl15-explicit CONTRACT_BASE="$contract015"

run R14 "$wb14" decl14
run R15a "$wb" decl14
same R15a R14
run R15b "$wb" decl15-explicit
same R15b R14

reset_repo; install_declaration decl15-explicit
(cd "$workbench_go" && WORKBENCH_DERIVED_ROOT="$repo" WORKBENCH_DERIVED_OUT="$out/derived-exports.json" \
  go test ./internal/setup -run TestDerivedExportsDump -count=1 >"$out/dump.log" 2>&1) || fail "derived-exports dump"
bun "$here/derived-report.mts" "$out/derived-exports.json" "$out" ${CENSUS:+"$CENSUS"} | tee "$out/derived-report.log"
reset_repo
bun "$here/independent-rule.mts" "$repo" "$out/independent-conforming.txt" | tee -a "$out/verdict.txt"
if cmp -s "$out/conforming.txt" "$out/independent-conforming.txt"; then
  echo "conforming set equals the independent re-implementation's ($(wc -l <"$out/conforming.txt") packages)" | tee -a "$out/verdict.txt"
else
  diff "$out/conforming.txt" "$out/independent-conforming.txt" | tee "$out/conforming.diff"
  fail "the Go rule and the independent re-implementation disagree"
fi

derive decl15-derived CONTRACT_BASE="$contract015" DERIVED_EXPORTS_FOR="$out/conforming.txt"
echo "DerivedExports declarations: $(grep -c "exports = new DerivedExports {}" "$out/decl15-derived/workbench.pkl")" | tee -a "$out/verdict.txt"
run R15c "$wb" decl15-derived
same R15c R14
echo "PASS" | tee -a "$out/verdict.txt"
echo "scratch $scratch"
