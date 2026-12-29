package compat

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
)

// Review checks Git blobs, not just what's visible in the working tree.
// Diagnostics intentionally avoid echoing untrusted paths and file contents.
type Review struct {
	Repo       string
	Staged     bool
	Base, Head string
	AllowCode  bool
}

func (g Review) git(limit int64, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = g.Repo
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, errors.New("无法读取 Git 输出")
	}
	if cmd.Start() != nil {
		return nil, errors.New("无法执行 Git")
	}
	data, err := io.ReadAll(io.LimitReader(stdout, limit+1))
	stdout.Close()
	exit := cmd.Wait()
	if err != nil || exit != nil || int64(len(data)) > limit {
		return nil, errors.New("Git 检查失败，请核对分支、完整历史和变更大小")
	}
	return data, nil
}

func (g Review) resolve(ref string) (string, error) {
	b, err := g.git(128, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil || !commitPattern.MatchString(strings.TrimSpace(string(b))) {
		return "", errors.New("找不到有效的 Git 提交，请获取主分支的完整历史")
	}
	return strings.TrimSpace(string(b)), nil
}

type batch struct {
	count, other int
	verified     map[string]bool
}

func (g Review) checkChanges(b *batch, base string, revs ...string) error {
	args := []string{"diff", "--raw", "--no-renames", "--no-ext-diff", "--no-abbrev", "-z"}
	args = append(args, revs...)
	raw, err := g.git(4<<20, append(args, "--")...)
	if err != nil {
		return err
	}
	fields := bytes.Split(raw, []byte{0})
	if len(fields)%2 != 1 {
		return errors.New("变更格式异常")
	}
	for i := 0; i < len(fields)-1; i += 2 {
		meta := strings.Fields(string(fields[i]))
		path := string(fields[i+1])
		if !strings.HasPrefix(path, Directory+"/") {
			b.other++
			continue
		}
		if len(meta) != 5 || meta[0] != ":000000" || meta[1] != "100644" || meta[4] != "A" || !commitPattern.MatchString(meta[3]) {
			return errors.New("报告只能新增不可执行的普通文件，不能修改或移除旧报告")
		}
		size, err := g.git(64, "cat-file", "-s", meta[3])
		n, parseErr := strconv.Atoi(strings.TrimSpace(string(size)))
		if err != nil || parseErr != nil || n <= 0 || n > MaxBytes {
			return errors.New("报告大小无效")
		}
		data, err := g.git(MaxBytes, "cat-file", "blob", meta[3])
		if err != nil {
			return err
		}
		r, err := CheckFile(strings.TrimPrefix(path, Directory+"/"), data)
		if err != nil {
			return fmt.Errorf("Git 中的第 %d 份报告无效，%w", b.count+1, err)
		}
		if !b.verified[r.Revision] {
			if _, err := g.git(1, "merge-base", "--is-ancestor", r.Revision, base); err != nil {
				return errors.New("报告所用版本不在目标分支历史，请使用主分支构建实测")
			}
			b.verified[r.Revision] = true
		}
		b.count++
	}
	return nil
}

// Check reviews staged files, or every new commit in a pull request. Checking
// the intermediate commits catches private material removed in a later commit.
func (g Review) Check() (int, error) {
	b := batch{verified: map[string]bool{}}
	if g.Staged {
		if g.AllowCode || g.Base != "" || g.Head != "" {
			return 0, errors.New("暂存区检查不能同时指定分支")
		}
		base, err := g.resolve("HEAD")
		if err != nil {
			return 0, err
		}
		if err := g.checkChanges(&b, base, "--cached", base); err != nil {
			return 0, err
		}
	} else {
		if g.Base == "" {
			return 0, errors.New("请选择 --staged 或 --base 目标分支")
		}
		if g.Head == "" {
			g.Head = "HEAD"
		}
		base, err := g.resolve(g.Base)
		if err != nil {
			return 0, err
		}
		head, err := g.resolve(g.Head)
		if err != nil {
			return 0, err
		}
		revisions, err := g.git(256<<10, "rev-list", "--reverse", base+".."+head)
		if err != nil {
			return 0, err
		}
		for _, commit := range strings.Fields(string(revisions)) {
			if !commitPattern.MatchString(commit) {
				return 0, errors.New("提交历史格式异常")
			}
			if err := g.checkChanges(&b, base, commit+"^1", commit); err != nil {
				return 0, err
			}
		}
	}
	if b.other > 0 && (b.count > 0 || !g.AllowCode) {
		return 0, errors.New("报告 PR 只能包含新报告，请把其他变更放到单独分支")
	}
	if b.count == 0 && !g.AllowCode {
		return 0, errors.New("没有可提交的新报告")
	}
	return b.count, nil
}
