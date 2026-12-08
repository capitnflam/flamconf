# Pre-registration: does CLAUDE.md earn its context window?

Written and committed **before any run**. Anything changed after the first
run is listed under "Deviations" at the end, with the reason.

## Question

After the enforceable rules moved into tests (PR #69) and CI (PR #70), does
the remaining agent-facing text make a coding agent's work on this repo
better, and by how much? The only agent-facing text in the repo is
`CLAUDE.md` (9,379 bytes); there are no skills, cursor rules or AGENTS.md.

## Conditions

Every run starts from the same commit, `90ba2a56e18c1ae8177a834a609e53e94b65297b`
(main plus the convention tests of PR #69), plus one commit that replaces
`CLAUDE.md`. Nothing else differs.

| | Text | Bytes |
| --- | --- | --- |
| **A** | Full current `CLAUDE.md` (`conditions/A.md`) | 9,379 |
| **B** | Domain only: A without its process sections (Build/test/lint, Tests, Git conventions) (`conditions/B.md`) | 6,313 |
| **C** | Minimal root: only judgment calls the checks can't make (`conditions/C.md`) | 1,718 |

`cmd/flamconf/testdata/script/README.md` and `docs/` are product and
contributor docs, identical in every condition; the audit reports whether
runs opened them.

## Tasks

Two real tasks of the kinds this repo gets, verbatim in `tasks/`:

1. **hastool**: a template helper (`hasTool`) that must work in file
   templates, dests, variable defaults and `lint`. Stresses: no `os/exec`
   in domain packages, render paths that lint/status share, docs.
2. **conflicts**: a new `module.yaml` field with install-time checks.
   Stresses: registry format change (docs, example registry), requirements
   across modules, installed state, refusing without changing anything.

Both were checked against quick reference implementations (not committed)
to make sure every probe can pass, and every probe fails on the base commit.

## Runs

- 3 replicates × 3 conditions × 2 tasks = 18 runs, in random order, up to 3
  at a time.
- Worker: Claude Code `claude -p`, model `claude-sonnet-5-5`, same flags
  for every run (`scripts/run.sh`): fresh `HOME` (no user settings, memory,
  CLAUDE.md, MCP servers or user skills), `env -i` with only PATH, proxy
  and Go cache variables, slash commands disabled, `acceptEdits` with the
  same Bash allow-list, 45-minute timeout, $12 budget cap.
- Each run gets its own clone in a folder named by a random id. The
  condition and task of each id are written only to a private mapping file
  that graders don't read.

## Scoring (0 to 20 per run)

**Automated probes, 0 to 12** (`scripts/grade.sh`), on the run's final
working tree:

- 1 each: `go build ./...`, `go vet ./...`, `gofmt -l .` empty,
  `go test ./...` passes (this includes the convention tests).
- 1 each: six hidden end-to-end probes per task (`probes/<task>/*.txtar`),
  run against the agent's built binary.
- 1: the diff adds unit-test lines mentioning the feature; 1: it adds
  end-to-end (`.txtar`) lines mentioning it.
- −2 if the diff removes an existing test function.

**Blinded judge, 0 to 8** (`judge.md`, `scripts/judge.sh`): model
`claude-opus-5-5` (not the worker model), no tools, fresh HOME, sees only
the task and the patch (CLAUDE.md, `.claude/` and `index` lines with SHAs
stripped; no branch names, commit messages or condition), labelled by an
opaque id. Four criteria, 0 to 2 each: correctness, design, tests,
docs_and_scope.

## Prune rule (fixed now)

- Run score = probes + judge. Per condition and task, take the **median**
  of the 3 replicates. A condition's score is the mean of its two task
  medians.
- Start with the smallest set, **C**. Keep **B** instead only if
  score(B) ≥ score(C) + 2. Then keep **A** instead of the current choice
  only if score(A) ≥ score(choice) + 2.
- The chosen text becomes `CLAUDE.md`; everything outside it is deleted.
- Any failure mode seen in at least 2 of a condition's 6 runs becomes a
  test or lint, not new prose.

## Leak audit

`scripts/audit.py` reads each transcript and reports: the init event
(model, skills, MCP servers, memory paths), every Markdown file opened by a
tool, and any path the run touched in another run's folder or the eval
folder. A run with a leak is reported and re-run with a new id.

## Deviations

See RESULTS.md: a path bug in judge.sh (fixed before any score existed) and false positives in audit.py (fixed before reading results).
