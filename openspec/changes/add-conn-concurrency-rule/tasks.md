# Tasks

## 1. Research (decision gate)

- [ ] 1.1 Prototype the parent-use refinement and document the result in
      design.md; verify on a scratch fixture that the prototype:
      - finds the receiver of a `go` call in `Common().Args[0]` for a static
        call and in `Common().Value` for an invoke (`pgx.Tx`);
      - tracks interface-typed `pgx.Tx` through its `Alloc` slot (loads only,
        no `MakeInterface`/`ChangeInterface` unwrapping);
      - reports "Conn captured by a goroutine", "Method call started as a
        goroutine", the loop forms (`go use(conn, item)` and a closure capturing
        a slot declared outside the loop), and two spawns sharing one value;
      - stays silent for "Sequential handoff is not flagged" and for a slot
        declared inside the loop (one connection per goroutine; the `Alloc`
        exclusion of design.md D2)
- [ ] 1.2 Extend `scripts/measure-fp.sh` to pass extra driver flags (e.g.
      `-pgx-conn-concurrency=true`) so that an off-by-default rule can be
      exercised; run a corpus false-positive estimation with
      `scripts/fetch-corpus.sh` + `scripts/measure-fp.sh` on a prototype branch
      and label every report by hand (target: document the measured
      false-positive rate in design.md); verify the measurement covers the
      corpus
- [ ] 1.3 Decide go/no-go at the gate; if no-go: remove the delta spec from this
      change and close the change as abandoned (record the decision in design.md)
- [x] 1.4 Decide whether the spec delta needs the two cases the fixture dump
      added ("a slot declared inside the loop is not flagged", "two goroutines
      sharing one value are flagged"); if yes, add the scenarios before 2.3
      (both scenarios added to the delta on 2026-12-02)

## 2. Implementation (only after the gate passes)

- [ ] 2.1 Hoist the tx-interval primitives (`dominates`, `dominatedByAny`,
      `blockOf`, `sameValue`) from `internal/rules/txpoolbypass` into
      `internal/rules/rulesutil` and reuse them from `txpoolbypass` and
      `acquirerelease`; apply on top of the `extend-lint-rule-catalog` version
      of `txpoolbypass.go`; verify `go test ./internal/rules/...`
- [ ] 2.2 Implement `internal/rules/connconcurrency` (severity Info, Phase P2,
      `OffByDefault: true`) anchored on `*ssa.Go` instructions per design.md D1,
      requiring `ssainfra.Analyzer` and no-op when `ssainfra.Pkg(pass) == nil`;
      verify the rule is registered with the stable ID `pgx-conn-concurrency`
- [ ] 2.3 Add analysistest fixtures for every scenario: "Conn captured by a
      goroutine", "Method call started as a goroutine", "Sequential handoff is
      not flagged", "Deferred closure is not flagged", "Two goroutines share one
      value", "A slot declared inside the loop is not flagged" (negative cases
      in a `.go` file with no `// want` directives); verify `go test
      ./internal/rules/connconcurrency/...`
- [ ] 2.4 Add the enablement tests "The rule is disabled by default" / "Explicit
      enablement" alongside `TestOffByDefaultPolicy`; verify `go test
      ./internal/core/...`

## 3. Integration and documentation

- [ ] 3.1 Register the rule in `internal/rules/rules.go` (blank import of
      `internal/rules/connconcurrency`); verify the registry lists the rule
- [ ] 3.2 Regenerate `docs/rules.md` (`UPDATE_DOCS=1 go test ./internal/registry/
      -run TestDocsUpToDate`); verify the test passes without `UPDATE_DOCS`
      afterwards
- [ ] 3.3 Update the AGENTS.md off-by-default list with `pgx-conn-concurrency`
- [ ] 3.4 Final integration check: `go build ./...`, `go test ./...`,
      `golangci-lint run ./...`; verify a green run

## 4. Follow-up

- [ ] 4.1 Measure the false-positive rate on the corpus of real open-source
      projects (`scripts/fetch-corpus.sh`, `scripts/measure-fp.sh`); record the
      result in docs
- [ ] 4.2 Consider a severity upgrade and the v2 scope (errgroup `g.Go` via the
      loopclosure `goInvoke` precedent, channel sends) based on the measurement
- [ ] 4.3 Implement synchronization recognition per design.md D7 (WaitGroup /
      errgroup `Wait` tied to a `.Done()` in the goroutine body, unconditional
      done-channel receive whose close/send is not followed by uses of the slot
      in the goroutine), re-run the corpus measurement, and add the spec
      scenario for the suppressed pattern

## Workflow

- Archive the change after review per the project process.
