# Nightly mutation jobs (TST-020)

The `mutation-operators` job in `.github/workflows/nightly.yml` runs `scripts/mutate`
on each security package. Every executed mutant reruns the package's whole test
suite (about 3-4 s each on a hosted runner), so the big packages are split over
several jobs; the 2026-12-22 run took 98 min for `iam` and 102 min for `client`
in one job, and `oauth`, `authn`, `idp` and `middleware` passed the old 120 min limit.

- **Small packages** have one matrix entry without `shard` and gate in that job:
  `go run ./scripts/mutate -gate docs/testing/mutation-baseline.md <pkg>`.
- **Sharded packages** have one matrix entry per shard (`shard: i/n`). A shard runs
  `go run ./scripts/mutate -shard i/n -json shard.json <pkg>`: it keeps the mutants
  whose index in the stable mutant list (files in name order, then source offset)
  is `i-1` modulo `n`, and writes its raw counts and the key of each LIVED mutant.
  A shard never gates: its result is partial.
- **`mutation-gate`** (job "Mutation (sharded packages)") downloads every shard file,
  sums them per package and applies the waivers and the baseline gate once, with
  `go run ./scripts/mutate -aggregate -gate docs/testing/mutation-baseline.md shards/*/shard.json`.
  It fails when a package's shards are not all present (a failed or cancelled shard
  job), so the gate never judges a fraction of the mutants.
- Each job has a 60 min timeout. When a shard approaches it, raise that package's `n`
  in the matrix (shards 1..n must all be listed).

Locally nothing changes: `go run ./scripts/mutate -gate ... <pkg>` still runs the
whole package in one process. To reproduce a sharded run, run each shard with
`-shard i/n -json file` and then `-aggregate file...`.
