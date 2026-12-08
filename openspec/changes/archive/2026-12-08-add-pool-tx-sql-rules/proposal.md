# Proposal: add-pool-tx-sql-rules

## Why

Six verified gaps in the rule catalog leave pool/transaction lifecycle and SQL
hygiene bugs unguarded: releasing a pooled connection with an open transaction
makes pgxpool destroy the connection (`pgxpool.Conn.Release`, `TxStatus() != 'I'`
→ `res.Destroy()`, pgxpool/conn.go:32-33); SQL built with `fmt.Sprintf` or
concatenation reaches pgx query methods without any injection guard; a pool and
its connections lack close-hygiene checks; `SendBatch` inside a loop loses the
batch round-trip amortization; `WaitForNotification` on a pooled connection
starves the pool; and `pgx-exec-in-loop` does not see `pgx.Tx` receivers.

## What Changes

- New default-on P2 rule `pgx-release-with-open-tx` (High): report `Release()`
  on a pooled connection whose transaction is not committed or rolled back on
  that path (defer-declaration order respected; `Hijack()` suppresses).
- New default-on P2 rule `pgx-pool-conn-close` (Low): report `Close()` on the
  underlying `*pgx.Conn` of a pooled connection instead of `Release()`.
- New off-by-default P1 rule `pgx-sql-concat` (Medium): report SQL arguments
  built with `fmt.Sprintf`/`+` involving non-constant operands; SQL-keyword
  heuristic; `pgx.Identifier.Sanitize()` results are trusted.
- New off-by-default P1 rule `pgx-pool-close-missing` (Low): pool created in a
  package, no `Close()` anywhere in it (per-package analysis).
- New off-by-default P1 rule `pgx-sendbatch-in-loop` (Info): `SendBatch` called
  inside a loop body.
- New off-by-default P2 rule `pgx-waitfornotification-hold` (Medium):
  `WaitForNotification` on a connection obtained from `pool.Acquire()`.
- `pgx-exec-in-loop` extended: the receiver guard learns `pgx.Tx` (the method
  set already covers `QueryRow`; the spec is aligned with it), keeping the
  loop-invariant-receiver behavior.
- `Off-by-default policy` requirement extended with the four new off-by-default
  rules.

## Capabilities

### New Capabilities

(none — the rules join the existing `lint-rules` capability)

### Modified Capabilities

- `lint-rules`: ADDED the `pgx-release-with-open-tx rule`, `pgx-pool-conn-close
  rule`, `pgx-sql-concat rule`, `pgx-pool-close-missing rule`,
  `pgx-sendbatch-in-loop rule`, and `pgx-waitfornotification-hold rule`
  requirements; MODIFIED the `pgx-exec-in-loop rule` and `Off-by-default policy`
  requirements.

## Impact

- Affected code (implementation phase): new packages `internal/rules/
  releasewithopentx`, `poolconnclose`, `sqlconcat`, `poolclosemissing`,
  `sendbatchinloop`, `waitfornotificationhold`; `internal/rules/execinloop`
  receiver guard extended; blank imports in `internal/rules/rules.go`;
  regenerated `docs/rules.md`; README rule list and
  `docs/corpus-calibration.md` decision column.
- No new configuration-flag plumbing: per-rule boolean flags are registered
  automatically from the registry (all new switches are valueless flags, so
  `valueFlagNames` is unchanged).
- Design decision D9 respected: detection via import paths and type
  information only; no pgx imports.
- Follow-up: corpus false-positive measurement (`scripts/fetch-corpus.sh`,
  `scripts/measure-fp.sh`) for the two default-on rules; any rule with an
  unacceptable rate moves off-by-default per the catalog policy.
