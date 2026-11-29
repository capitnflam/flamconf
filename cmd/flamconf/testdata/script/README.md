# End-to-end tests

Each `.txtar` file here is a scenario run by `TestScripts` in
`cmd/flamconf/main_test.go` with
[testscript](https://pkg.go.dev/github.com/rogpeppe/go-internal/testscript):
it runs the `flamconf` binary like a user would, then checks what ended up on
disk. The files listed after the commands (`-- path --`) are written into a
fresh work folder (`$WORK`) first, usually a small registry and the expected
results.

```sh
go test ./cmd/flamconf                        # every scenario
go test ./cmd/flamconf -run TestScripts/update -v
```

Each scenario gets its own folders, so none touches the real home or config:

| Variable | Is |
| --- | --- |
| `HOME`, `USERPROFILE` | `$WORK/home`, where `~` destinations go |
| `LOCALAPPDATA` | `$WORK/home/AppData/Local` |
| `CONFIG`, `FLAMCONF_CONFIG_DIR` | `$WORK/config`, flamconf's config folder |
| `ORIGIN_URL` | a `file://` URL for a git repository the scenario creates in `$WORK/origin` |
| `GIT_CONFIG_GLOBAL` | a git config with a test identity, for `exec git` |

Besides testscript's own commands (`exec`, `stdout`, `cmp`, `exists`, ...):

- `islink path [target]`: `path` is a symlink, pointing to `target` if given.
- `isfile path`: `path` is a regular file, not a link.
- `waitfor path regexp`: wait (up to 30 seconds) until the file at `path`
  matches `regexp`, to check what a command started in the background with
  `&` does, such as `flamconf watch`. Stop it with `kill`, then `wait` for
  its output.
- `fakeedit`: an editor for `EDITOR=fakeedit`, which appends
  `$FAKEEDIT_TEXT` and a newline to each file it opens, and exits with
  status 1 when `$FAKEEDIT_FAIL` is set.
- `[symlinks]`: true where symlinks can be created (on Windows, only with
  Developer Mode or an elevated shell). Scenarios that check links start with
  `[!symlinks] skip`. With `FLAMCONF_E2E_REQUIRE_SYMLINKS=1` set, as in CI,
  it fails instead of skipping.
- `env FLAMCONF_E2E_NO_SYMLINKS=1` makes flamconf act as on a machine where
  symlinks can't be created, to test the copy fallback on every OS.

Paths in flamconf's output use the OS separator (`~\.zshrc` on Windows), so
check files on disk rather than paths in output, or match separators with `.`.
