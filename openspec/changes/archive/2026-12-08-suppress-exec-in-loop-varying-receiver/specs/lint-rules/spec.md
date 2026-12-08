## MODIFIED Requirements

### Requirement: pgx-exec-in-loop rule
The analyzer SHALL report (Medium) when `Exec`/`Query`/`QueryRow` is called
inside a `for` loop on a receiver that is invariant across loop iterations
and refers to a concrete pgx type, without `Batch`/`CopyFrom` in the same
block. Calls whose receiver depends on the loop iteration (manual
cross-shard fan-out over several pools) SHALL NOT be reported. Retry loops
with backoff are exempt.

Phase: P1.

#### Scenario: Exec in a loop
- **WHEN** `Exec` is called inside `for ... range items` on a loop-invariant receiver (`pool.Exec`) without `Batch`/`CopyFrom` in the same block
- **THEN** the analyzer reports a `pgx-exec-in-loop` diagnostic

#### Scenario: Retry loop is not flagged
- **WHEN** `Exec` is inside a retry loop containing `time.Sleep` or a backoff call between attempts
- **THEN** no diagnostic is reported

#### Scenario: Loop-varying receiver is not flagged
- **WHEN** the receiver of the call depends on the loop variables — directly (`shard.Query` ranging over `shards`, `r.shards[k].Query` ranging over `m`) or through an assignment inside the loop body (`shard := r.shards[i]; shard.Query`)
- **THEN** no diagnostic is reported

#### Scenario: Loop-invariant alias is still reported
- **WHEN** a local assigned inside the loop body from an expression independent of the loop variables is used as the receiver (`shard := r.shards[shardID]` where `shardID` is declared before the loop)
- **THEN** the analyzer reports a `pgx-exec-in-loop` diagnostic
