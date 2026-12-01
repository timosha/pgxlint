#!/usr/bin/env bash
# fetch-corpus.sh - clone a corpus of open-source projects that use jackc/pgx v5.
#
# The corpus is required before any rule joins the default set: each rule's
# false-positive rate is measured on these projects (see measure-fp.sh).
#
# Usage: scripts/fetch-corpus.sh [target-dir]   (default: corpus/)
set -euo pipefail

TARGET_DIR="${1:-corpus}"
mkdir -p "$TARGET_DIR"

# Projects selected by the jackc/pgx/v5 import, spanning usage styles:
# pgx-native libraries (river), migration tooling with pgx drivers (goose),
# and the upstream driver itself as a self-check sample. Shallow clones to
# keep the corpus cheap; every project must import jackc/pgx/v5.
PROJECTS=(
  "riverqueue/river"     # Postgres-backed job queue, pgx-native
  "pressly/goose"        # migration tool with a pgx v5 driver
  "jackc/pgx"            # upstream driver (self-check)
)

for repo in "${PROJECTS[@]}"; do
  name="$(basename "$repo")"
  dest="$TARGET_DIR/$name"
  if [ -d "$dest/.git" ]; then
    echo "skip $name (already cloned)"
    continue
  fi
  echo "clone $repo"
  git clone --quiet --depth 1 "https://github.com/$repo.git" "$dest" || {
    echo "WARN: failed to clone $repo" >&2
  }
done

echo "corpus ready in $TARGET_DIR"
