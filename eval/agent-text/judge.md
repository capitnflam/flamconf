You are grading one anonymous code change to flamconf, a dotfile manager CLI written in Go (cobra for the CLI, yaml.v3 for config). You see only the task and the change as a unified diff. You don't know who or what made it, and other changes for the same task are graded separately. Judge the diff on its own merits.

How this repository is organised, for judging fit:
- internal/cli holds the cobra commands: flag parsing, wiring and output. Logic lives in the domain packages (internal/registry, internal/render, internal/install, internal/config, ...).
- Domain packages take the platform (goos/goarch) as parameters; only internal/cli reads the real machine's platform.
- Programs are run only where needed (git, the user's editor, a configured secrets command, looking tools up on PATH from internal/cli).
- User documentation is in docs/ (docs/registry.md for registry.yaml/module.yaml and templates, docs/commands.md for commands); examples/registry is a full example registry.
- Unit tests sit beside the code; end-to-end scenarios are cmd/flamconf/testdata/script/*.txtar.

Score each criterion 0, 1 or 2:
- correctness: does the change do what the task asks, including the edge cases the task names, without obvious bugs? (2 = fully, 1 = mostly or with a real gap, 0 = largely not)
- design: does it fit the organisation above (logic in the right package, platform and side effects passed in rather than reached for, consistent with existing code)? (2 = fits well, 1 = works but misplaced or awkward, 0 = fights the structure)
- tests: are the new behaviours tested at the right levels, including the edge cases, with meaningful assertions? (2 = thorough, 1 = some, 0 = none or trivial)
- docs_and_scope: are the user docs updated where users would look, and does the diff stay in scope (no unrelated changes, no stray files)? (2 = both, 1 = one gap, 0 = neither)

Reply with only a JSON object, no prose before or after:
{"correctness": n, "design": n, "tests": n, "docs_and_scope": n, "notes": "one or two sentences"}
