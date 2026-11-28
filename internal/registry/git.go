package registry

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Clone clones the git repository at url, with its submodules, into dest.
// The clone follows branch, or the repository's default branch if branch is
// empty. Git's progress goes to progress.
//
// A dest that already exists is replaced only once the new clone is
// complete: installed links point into it, so a failed clone leaves the old
// one as it was.
func Clone(url, branch, dest string, progress io.Writer) error {
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	// Clone next to dest, so the final rename stays on one filesystem.
	tmp, err := os.MkdirTemp(parent, filepath.Base(dest)+".new-*")
	if err != nil {
		return err
	}
	args := []string{"clone", "--recurse-submodules"}
	if branch != "" {
		args = append(args, "--branch", branch)
	}
	git := exec.Command("git", append(args, "--", url, tmp)...)
	git.Stdout, git.Stderr = progress, progress
	if err := git.Run(); err != nil {
		_ = os.RemoveAll(tmp)
		return fmt.Errorf("cloning %s: %w (is it a folder that exists, or a git URL?)", url, err)
	}
	if err := os.RemoveAll(dest); err != nil {
		_ = os.RemoveAll(tmp)
		return fmt.Errorf("replacing the clone at %s: %w", dest, err)
	}
	return os.Rename(tmp, dest)
}

// OriginURL returns the URL the clone at dir was cloned from.
func OriginURL(dir string) (string, error) {
	return gitOut(dir, "remote", "get-url", "origin")
}

// CurrentBranch returns the branch the clone at dir has checked out.
func CurrentBranch(dir string) (string, error) {
	return gitOut(dir, "symbolic-ref", "--short", "HEAD")
}

// Commit is one commit pulled into a registry clone.
type Commit struct {
	Hash    string // abbreviated
	Subject string
}

// Changes is what an update brought into a registry clone.
type Changes struct {
	// Old and New are the commits the clone was at before and after.
	Old, New string
	Commits  []Commit
	// Files are the registry-relative, slash-separated paths that changed,
	// each with git's status letter (A, M, D, R...).
	Files []ChangedFile
}

// ChangedFile is a file an update added, changed or removed.
type ChangedFile struct {
	Status string
	Path   string
}

// UpToDate reports whether the update brought nothing new.
func (c *Changes) UpToDate() bool { return c.Old == c.New }

// Pull brings the git clone at dir up to date with its upstream, fast-forward
// only, then updates its submodules. It never merges or rebases: a clone with
// commits of its own, or local edits the update would overwrite, is left as
// it was and an error says why.
func Pull(dir string) (*Changes, error) {
	old, err := gitOut(dir, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	if _, err := gitOut(dir, "pull", "--ff-only", "--quiet", "--no-recurse-submodules"); err != nil {
		return nil, fmt.Errorf("%w\nThe registry clone at %s can't be fast-forwarded. If you edited files there (installed links point into it), commit and push those changes, or stash them, then run update again.", err, dir)
	}
	if _, err := gitOut(dir, "submodule", "update", "--init", "--recursive", "--quiet"); err != nil {
		return nil, err
	}
	return changesBetween(dir, old, "HEAD")
}

// Incoming fetches the clone's upstream and reports what Pull would bring
// in, without changing the clone's files.
func Incoming(dir string) (*Changes, error) {
	if _, err := gitOut(dir, "fetch", "--quiet"); err != nil {
		return nil, err
	}
	old, err := gitOut(dir, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	return changesBetween(dir, old, "@{upstream}")
}

func changesBetween(dir, old, newRef string) (*Changes, error) {
	newRev, err := gitOut(dir, "rev-parse", newRef)
	if err != nil {
		return nil, err
	}
	c := &Changes{Old: old, New: newRev}
	if c.UpToDate() {
		return c, nil
	}
	log, err := gitOut(dir, "log", "--no-decorate", "--format=%h %s", old+".."+newRev)
	if err != nil {
		return nil, err
	}
	for _, line := range lines(log) {
		hash, subject, _ := strings.Cut(line, " ")
		c.Commits = append(c.Commits, Commit{Hash: hash, Subject: subject})
	}
	names, err := gitOut(dir, "diff", "--name-status", "--no-renames", old, newRev)
	if err != nil {
		return nil, err
	}
	for _, line := range lines(names) {
		status, path, ok := strings.Cut(line, "\t")
		if ok {
			c.Files = append(c.Files, ChangedFile{Status: status, Path: path})
		}
	}
	return c, nil
}

// gitOut runs git in dir and returns its trimmed output, or an error with
// what git printed.
func gitOut(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", args[0], msg)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// lines splits git output into lines, accepting CRLF.
func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}
