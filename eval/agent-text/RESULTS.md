# Results: agent-text ablation (2026-12-08)

Pre-registered in `PREREGISTRATION.md` (commit c8be8fd, pushed before the
first run). Raw data: `results/results.json` (every run's probes, judge
scores and notes, files opened, cost) and `results/patches/` (the blinded
patches the judge saw).

## Scorecard (0 to 20 per run; median of 3 per task)

| Condition | Bytes | hastool | conflicts | **Score** | Runs |
| --- | --- | --- | --- | --- | --- |
| A, full CLAUDE.md | 9,379 | 16 (16, 16, 18) | 20 (19, 20, 20) | **18.0** | 6 |
| B, domain only | 6,313 | 16 (15, 16, 17) | 19 (17, 19, 19) | **17.5** | 6 |
| C, minimal root | 1,718 | 18 (18, 18, 18) | 20 (19, 20, 20) | **19.0** | 6 |

**Prune rule outcome: C.** B didn't beat C by 2 or more (−1.5), and neither
did A (−1.0). C becomes CLAUDE.md, and the rest of the text is deleted.

## What separated the conditions

Every one of the 18 runs built, passed vet, gofmt and the full test suite
(including the convention tests), and passed all 6 hidden behaviour probes.
The automated probes were at their ceiling, so the gaps came from tests
the agent added and from the judge:

- **End-to-end scenario added**: C 6/6, A 4/6, B 1/6. B is the only text
  without the "add an e2e scenario" sentence. **This sentence earns its
  place.**
- **Where the PATH lookup went (hastool)**: A and B each put `exec.LookPath`
  in `internal/registry` in 2 of 3 runs (judge design score 0). The
  per-package `os/exec` allow-list let that pass because the registry
  package runs git. C runs injected a lookup function from `internal/cli`
  (3/3). The longer texts didn't prevent this, and the layout section may
  have suggested `registry` as its home. **Now a test**: `os/exec` is
  allowed per file (PR #69).
- **Helper docs and e2e**: covered by a new convention test (every template
  function documented and used by a scenario), so a new helper can't skip
  either.

## Files opened (transcript audit)

- `CLAUDE.md` was never opened with a tool (it's in the system prompt).
- `docs/registry.md` 18/18, `docs/changelog.md` 12/18, `docs/commands.md`
  7/18, `README.md` 6/18, `docs/files.md` 1/18.
- `cmd/flamconf/testdata/script/README.md`: 1/18, through a grep. It stays:
  it's contributor docs for humans too, and wasn't under test.
- Never opened: `docs/index.md`, `install.md`, `quickstart.md`,
  `troubleshooting.md`, `internal/registry/scaffold/README.md`,
  `examples/registry/nvim/nvim/README.md`. These are product docs or
  scaffold content, not agent text, so they weren't pruned.
- Init events: no MCP servers, no user skills, memory in the run's own
  fresh HOME. No run touched another run's folder or the eval folder.

## Limits

- One worker model (Sonnet 5.5, about 90 s and $0.34 per run; $6.12 in
  total) and two tasks. Three replicates detect only large effects. The
  rule puts the burden on the larger text, and the differences here are
  1 to 1.5 points.
- The judge (Opus 5.5) is from the same model family as the worker. Its
  prompt describes the repo's structure, identically for every patch.
- The base commit already had the convention tests, so all conditions got
  the same automated feedback. That's the point being measured: does text
  add anything beyond the checks?

## Deviations from the pre-registration

- `scripts/judge.sh` wrote its output relative to a temp folder, so the
  first judging pass produced no scores. It was fixed to use absolute paths
  and run again. No score existed before the fix.
- `scripts/audit.py` matched module paths and `cmd/flamconf/...` fragments
  as absolute paths and reported false leaks. The regex now only takes
  paths that start a word. This was fixed before reading any results.
- Added `scripts/orchestrate.sh` and `scripts/grade-all.sh`, the drivers
  actually used.
