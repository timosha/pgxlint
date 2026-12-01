#!/usr/bin/env bash
# measure-fp.sh - run the pgxlint standalone driver over the corpus and
# produce a per-project, per-rule diagnostic report for false-positive
# rate measurement.
#
# Usage: scripts/measure-fp.sh [corpus-dir] [report-file]
#   corpus-dir   default: corpus/
#   report-file  default: corpus/report.txt
#
# The report is required before any rule joins the default set (spec
# lint-rules, "Corpus measurement").
set -euo pipefail

CORPUS_DIR="${1:-corpus}"
REPORT="${2:-corpus/report.txt}"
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
  [ -f "$project/go.mod" ] || { echo "== $name: no go.mod, skipped" >> "$REPORT"; continue; }
  echo "== $name" >> "$REPORT"
  if ! ( cd "$project" && go list ./... >/dev/null 2>&1 ); then
    echo "   (does not compile; skipped)" >> "$REPORT"
    continue
  fi
  # The go/analysis checker prints diagnostics to stderr (exit code 3
  # when diagnostics are found); capture stderr into the report.
  ( cd "$project" && "$BIN" ./... >>"$REPORT" 2>&1 ) || true
done

echo "" >> "$REPORT"
echo "== rule totals" >> "$REPORT"
grep -oE '\[pgx-[a-z-]+\]' "$REPORT" | sort | uniq -c | sort -rn >> "$REPORT" || true

echo "report written to $REPORT"
