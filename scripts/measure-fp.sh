#!/usr/bin/env bash
# measure-fp.sh - run the pgxlint standalone driver over the corpus and
# produce a per-project, per-rule diagnostic report for false-positive
# rate measurement.
#
# Usage: scripts/measure-fp.sh [corpus-dir] [report-file] [extra flags...]
#   corpus-dir   default: corpus/
#   report-file  default: corpus/report.txt
#   extra flags  passed through to the standalone driver after the
#                packages, e.g. -pgx-conn-concurrency=true to exercise
#                an off-by-default rule; with no extra flags the driver
#                runs exactly as before (default configuration)
#
# The report is required before any rule joins the default set (spec
# lint-rules, "Corpus measurement").
set -euo pipefail

CORPUS_DIR="${1:-corpus}"
REPORT="${2:-corpus/report.txt}"
if [ "$#" -gt 2 ]; then
  shift 2
else
  shift "$#"
fi
EXTRA_FLAGS=("$@")
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$SCRIPT_DIR/.."

# All paths are resolved relative to the repository root because the script
# cds into each project directory.
case "$CORPUS_DIR" in /*) ;; *) CORPUS_DIR="$ROOT/$CORPUS_DIR" ;; esac
case "$REPORT" in /*) ;; *) REPORT="$ROOT/$REPORT" ;; esac

mkdir -p "$(dirname "$REPORT")"

BIN="$(mktemp -t pgxlint.XXXXXX)"
trap 'rm -f "$BIN"' EXIT

( cd "$ROOT" && go build -o "$BIN" ./cmd/pgxlint )

: > "$REPORT"

for project in "$CORPUS_DIR"/*/; do
  name="$(basename "$project")"
  # Monorepos may keep their Go module in a subdirectory (goharbor/harbor
  # keeps it in src/); fall back to the first nested go.mod at depth 2.
  module_dir="$project"
  if [ ! -f "$module_dir/go.mod" ]; then
    for nested in "$project"*/go.mod; do
      if [ -f "$nested" ]; then
        module_dir="${nested%go.mod}"
        break
      fi
    done
  fi
  [ -f "$module_dir/go.mod" ] || { echo "== $name: no go.mod, skipped" >> "$REPORT"; continue; }
  echo "== $name" >> "$REPORT"
  if [ "$module_dir" != "$project" ]; then
    echo "   (Go module in $(basename "$module_dir")/, analyzed from there)" >> "$REPORT"
  fi
  # The go/analysis checker prints diagnostics to stderr (exit code 3
  # when diagnostics are found); capture stderr into the report.
  #
  # Some repositories reference packages that are generated at build time
  # and absent from a shallow clone (goharbor/harbor generates its REST
  # API stubs), which makes "./..." fail to resolve entirely. In that
  # case fall back to analyzing only the packages that do resolve.
  lint_pkgs="./..."
  if ! ( cd "$module_dir" && go list ./... >/dev/null 2>&1 ); then
    # -e plus the Error/DepsErrors filter keeps only packages whose
    # transitive imports all resolve, so the driver sees a loadable set.
    resolved="$(cd "$module_dir" && go list -e -f '{{if and (not .Error) (not .DepsErrors)}}{{.ImportPath}}{{end}}' ./... 2>/dev/null || true)"
    if [ -z "$resolved" ]; then
      echo "   (does not compile; skipped)" >> "$REPORT"
      continue
    fi
    echo "   (partial: ./... does not fully resolve; analyzing $(printf '%s\n' "$resolved" | wc -l | tr -d ' ') loadable packages)" >> "$REPORT"
    lint_pkgs="$resolved"
  fi
  # Keep only pgx diagnostics in the report; packages that fail to
  # type-check produce per-analyzer "skipped" noise, tallied into a
  # single note instead.
  out="$(mktemp -t pgxfp.XXXXXX)"
  ( cd "$module_dir" && printf '%s\n' $lint_pkgs | xargs "$BIN" ${EXTRA_FLAGS[@]+"${EXTRA_FLAGS[@]}"} >>"$out" 2>&1 ) || true
  skips="$(grep -c 'analysis skipped due to errors in package' "$out" || true)"
  grep -E '\.go:[0-9]+:[0-9]+: \[pgx-' "$out" >> "$REPORT" || true
  if [ "$skips" -gt 0 ]; then
    echo "   ($skips analyzer skips on packages with type errors)" >> "$REPORT"
  fi
  rm -f "$out"
done

echo "" >> "$REPORT"
echo "== rule totals" >> "$REPORT"
grep -oE '\[pgx-[a-z-]+\]' "$REPORT" | sort | uniq -c | sort -rn >> "$REPORT" || true

echo "report written to $REPORT"
