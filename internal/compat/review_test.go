package compat

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repoFixture(t *testing.T) (string, func(...string) string, string) {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Test", "GIT_COMMITTER_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid", "GIT_COMMITTER_EMAIL=test@example.invalid")
		b, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, b)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-b", "main")
	git("commit", "--allow-empty", "-m", "fixture")
	base := git("rev-parse", "HEAD")
	git("switch", "-c", "compat/synthetic")
	return dir, git, base
}

func TestReviewUsesIndexAndEveryCommit(t *testing.T) {
	dir, git, base := repoFixture(t)
	r := fixture()
	r.Revision = base
	path, err := Write(dir, r)
	if err != nil {
		t.Fatal(err)
	}
	staged := Review{Repo: dir, Staged: true}
	branch := Review{Repo: dir, Base: "main"}
	if _, err = staged.Check(); err == nil {
		t.Fatal("empty stage")
	}
	git("add", "--", path)
	if n, err := staged.Check(); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	git("commit", "-m", "compat: synthetic test")
	if n, err := branch.Check(); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "extra.txt"), []byte("fictional"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "--", "extra.txt")
	git("commit", "-m", "additional file")
	git("rm", "extra.txt")
	git("commit", "-m", "remove it")
	branch.AllowCode = true
	if _, err = branch.Check(); err == nil {
		t.Fatal("accepted unrelated file from intermediate commit")
	}
	git("rm", path)
	if _, err = staged.Check(); err == nil {
		t.Fatal("accepted deletion")
	}
}

func TestReviewRejectsUnrelatedRevisionAndBadBlob(t *testing.T) {
	dir, git, base := repoFixture(t)
	r := fixture()
	path, err := Write(dir, r)
	if err != nil {
		t.Fatal(err)
	}
	git("add", "--", path)
	staged := Review{Repo: dir, Staged: true}
	if _, err = staged.Check(); err == nil {
		t.Fatal("accepted unknown revision")
	}
	git("restore", "--staged", path)
	r.Revision = base
	path, err = Write(dir, r)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := r.Encode()
	file := filepath.Join(dir, path)
	if err = os.WriteFile(file, []byte("local-sensitive"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "--", path)
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = staged.Check(); err == nil || strings.Contains(err.Error(), "local-sensitive") {
		t.Fatal("wrong snapshot or echoed content")
	}
}

func TestAllowCodeIsForSeparatePRs(t *testing.T) {
	dir, git, _ := repoFixture(t)
	if err := os.WriteFile(filepath.Join(dir, "file.go"), []byte("package sample\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "--", "file.go")
	git("commit", "-m", "code")
	g := Review{Repo: dir, Base: "main"}
	if _, err := g.Check(); err == nil {
		t.Fatal("unexpected code in report review")
	}
	g.AllowCode = true
	if n, err := g.Check(); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}
