package compat

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const Directory = "compat/reports"
const maxReports = 20000

func openReports(repo string, create bool) (*os.Root, error) {
	root, err := os.OpenRoot(repo)
	if err != nil {
		return nil, errors.New("无法打开仓库目录")
	}
	for _, p := range []string{"compat", "reports"} {
		if create {
			if err = root.Mkdir(p, 0755); err != nil && !os.IsExist(err) {
				root.Close()
				return nil, errors.New("无法建立报告目录")
			}
		}
		st, err := root.Lstat(p)
		if err != nil || !st.IsDir() {
			root.Close()
			return nil, errors.New("请在仓库根目录运行，不支持链接目录")
		}
		next, err := root.OpenRoot(p)
		root.Close()
		if err != nil {
			return nil, errors.New("无法打开报告目录")
		}
		root = next
	}
	return root, nil
}

func Write(repo string, r Report) (string, error) {
	rel, err := PathFor(r)
	if err != nil {
		return "", err
	}
	data, err := r.Encode()
	if err != nil {
		return "", err
	}
	root, err := openReports(repo, true)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if err := root.Mkdir(r.ID, 0755); err != nil && !os.IsExist(err) {
		return "", errors.New("无法建立条目目录")
	}
	st, err := root.Lstat(r.ID)
	if err != nil || !st.IsDir() {
		return "", errors.New("不允许链接条目目录")
	}
	f, err := root.OpenFile(filepath.FromSlash(rel), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
	if err != nil {
		return "", errors.New("这份报告已存在或无法创建，请勿覆盖")
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		root.Remove(filepath.FromSlash(rel))
		return "", errors.New("写入报告失败")
	}
	return Directory + "/" + rel, nil
}

func CheckFile(rel string, data []byte) (Report, error) {
	r, err := Decode(data)
	if err != nil {
		return Report{}, err
	}
	expected, err := PathFor(r)
	if err != nil || expected != rel {
		return Report{}, errors.New("目录、文件名或内容指纹不匹配")
	}
	return r, nil
}

func ReadAll(repo string) ([]Report, error) {
	root, err := openReports(repo, false)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var out []Report
	events := 0
	err = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		events++
		if events > 2*maxReports+2 {
			return errors.New("报告树过大")
		}
		if err != nil {
			return errors.New("报告目录不可读")
		}
		if path == "." {
			return nil
		}
		if d.IsDir() {
			if !idPattern.MatchString(path) {
				return errors.New("报告目录层级或编号无效")
			}
			return nil
		}
		info, e := d.Info()
		if e != nil || !info.Mode().IsRegular() || info.Size() > MaxBytes || info.Mode().Perm()&0111 != 0 {
			return errors.New("报告区只允许常规、不可执行的小型 JSON 文件")
		}
		if path == ".gitkeep" && info.Size() == 0 {
			return nil
		}
		if !strings.HasSuffix(path, ".json") || len(out) >= maxReports {
			return errors.New("报告文件类型或数量不符")
		}
		f, e := root.Open(filepath.FromSlash(path))
		if e != nil {
			return errors.New("无法打开报告")
		}
		data, e := io.ReadAll(io.LimitReader(f, MaxBytes+1))
		f.Close()
		if e != nil {
			return errors.New("无法读取报告")
		}
		r, e := CheckFile(path, data)
		if e != nil {
			return fmt.Errorf("第 %d 份报告无效，%w", len(out)+1, e)
		}
		out = append(out, r)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func Matrix(all []Report) string {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "共 %d 份报告。空白证据不计为通过。\n\n", len(all))
	if len(all) == 0 {
		return buf.String()
	}
	buf.WriteString("| 条目 | 发行版 · 语言 · 补丁 | 系统 | 版本 | 引擎线索 | 探测 | 路线 | 结论 | 通过 | 失败 | 未测 | 问题 |\n|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, r := range all {
		counts := map[string]int{}
		for _, v := range r.Checks {
			counts[v]++
		}
		route := r.Route
		if r.Scale > 0 {
			route += fmt.Sprintf(" %d×", r.Scale)
		}
		if r.Wine != "" {
			route += " " + r.Wine
		}
		p, _ := PathFor(r)
		fmt.Fprintf(&buf, "| [%s](%s/%s) | %s · %s · %s | %s | %s | %s | %s | %s | %s | %d | %d | %d | %s |\n",
			r.ID, Directory, p, r.Edition, r.Language, r.Patch, r.MacOS, r.Revision[:8], r.Engine, r.Probe, route, r.Summary(), counts[Passed], counts[Failed], counts[Unknown], r.Issue)
	}
	return buf.String()
}
