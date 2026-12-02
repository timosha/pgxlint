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

# Projects selected by a direct jackc/pgx/v5 require in go.mod (no
# "// indirect"), spanning usage styles: pgx-native libraries (river,
# nakama), pgx-native services (zitadel, spicedb, openfga), stdlib-driver
# applications (temporal, hydra, crowdsec), migration tooling with pgx
# drivers (goose), operators (cloudnative-pg), registries (harbor) and
# the upstream driver itself as a self-check sample. Shallow clones to
# keep the corpus cheap.
PROJECTS=(
  "riverqueue/river"              # Postgres-backed job queue, pgx-native
  "pressly/goose"                 # migration tool with a pgx v5 driver
  "jackc/pgx"                     # upstream driver (self-check)
  "goharbor/harbor"               # container registry; Go module lives in src/
  "temporalio/temporal"           # workflow engine, Postgres persistence via pgx/stdlib (large monorepo)
  "ory/hydra"                     # OAuth2 server, Postgres via pgx/stdlib
  "gravitational/teleport"        # access plane; Postgres backend uses pgx (large monorepo)
  "crowdsecurity/crowdsec"        # security engine, Postgres via pgx
  "zitadel/zitadel"               # identity provider, pgx-native eventstore
  "heroiclabs/nakama"             # game server, pgx-native
  "cloudnative-pg/cloudnative-pg" # Postgres operator, connects to instances with pgx
  "authzed/spicedb"               # permissions service, pgx-native datastore
  "openfga/openfga"               # authorization store, pgx-native datastore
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
