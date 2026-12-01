// Package missingrollback implements the pgx-missing-rollback rule (P1
// heuristic): a transaction opened with Begin has no deferred Rollback and
// no Rollback reachable in the same block.
package missingrollback
