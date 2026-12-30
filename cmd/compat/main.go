// Command compat drives local compatibility checks. It has no upload command.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/Lucent-Snow/Komorebi/internal/artemis"
	"github.com/Lucent-Snow/Komorebi/internal/compat"
	"github.com/Lucent-Snow/Komorebi/internal/gamedir"
	"github.com/Lucent-Snow/Komorebi/internal/playtest"
)

// Injected by make tools. Development builds are usable locally but cannot
// claim to have tested a public Git revision.
var revision = "local"

const help = `Komorebi · 兼容性实测
在仓库根目录运行，下列参数放在目录或测试编号之前

  ./build/compat demo
  ./build/compat scan [-probe] [-names] 游戏目录或目录集合 ...
  ./build/compat prepare [-fresh] 单部游戏根目录
      默认复制游戏目录内的存档。-fresh 跳过常见存档目录和游戏根目录下 UserData 的内容。
  ./build/compat play 测试编号
  ./build/compat report -route scan [-probe] 版本参数 [-write] 单部游戏根目录
  ./build/compat report -route native|wine 版本参数 [-wine-version 数字版本] [-pass 阶段,...] [-fail 阶段,... -issue 分类] [-write] 测试编号
  ./build/compat check
  ./build/compat review --staged
  ./build/compat review --base origin/main
  ./build/compat matrix

版本参数
  -id v数字|steam-数字|bgm-数字
  -edition %s
  -lang %s
  -patch %s
阶段 %s
分类 %s

默认仅预览。-names 会在本机显示文件夹名，切勿分享终端原文。
游戏、目录和存档均留在本机。作品编号和测试结论在提交 PR 后公开。
`

func usage(out io.Writer) {
	fmt.Fprintf(out, help, strings.Join(compat.Editions, "|"), strings.Join(compat.Languages, "|"), strings.Join(compat.Patches, "|"), strings.Join(compat.Stages, ","), strings.Join(compat.Issues, "|"))
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "未完成 ·", err)
		os.Exit(1)
	}
}

func flags(name string) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	return f
}

var badArgs = errors.New("参数不正确，运行 compat help 查看用法")

func root() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", errors.New("无法定位当前目录")
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return "", errors.New("工作目录不可用")
	}
	b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil || !strings.HasPrefix(string(b), "module github.com/Lucent-Snow/Komorebi\n") {
		return "", errors.New("请在 Komorebi 仓库根目录运行")
	}
	return dir, nil
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		usage(out)
		return nil
	}
	name, args := args[0], args[1:]
	switch name {
	case "demo":
		if len(args) != 0 {
			return badArgs
		}
		return demo(out)
	case "scan":
		return scan(args, out)
	}
	repo, err := root()
	if err != nil {
		return err
	}
	switch name {
	case "prepare":
		f := flags("prepare")
		fresh := f.Bool("fresh", false, "在新副本中留空常见存档目录")
		if f.Parse(args) != nil || f.NArg() != 1 || f.Arg(0) == "" {
			return badArgs
		}
		id, c, err := playtest.Prepare(repo, revision, f.Arg(0), *fresh)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "测试编号 %s · %s · 探测 %s · 未运行\n./build/compat play %s\n", id, c.Engine, c.Probe, id)
		if *fresh {
			fmt.Fprintln(out, "-fresh 已跳过常见存档目录和游戏根目录下 UserData 的内容。其他位置的存档仍可能生效。")
		}
		if revision == "local" {
			fmt.Fprintln(out, "当前是开发构建，仅可用于本地试跑。")
		}
	case "play":
		if len(args) != 1 {
			return badArgs
		}
		if err := playtest.Open(repo, revision, args[0]); err != nil {
			return err
		}
		fmt.Fprintln(out, "已打开实测副本。确认可信后手动启动，用新存档位，退出游戏后再生成报告。")
	case "report":
		return report(repo, args, out)
	case "review":
		f := flags("review")
		g := compat.Review{Repo: repo}
		f.BoolVar(&g.Staged, "staged", false, "检查 Git 暂存区")
		f.StringVar(&g.Base, "base", "", "目标分支")
		f.StringVar(&g.Head, "head", "", "待检查的分支")
		f.BoolVar(&g.AllowCode, "allow-code", false, "CI 也允许独立的代码 PR")
		if f.Parse(args) != nil || f.NArg() != 0 {
			return badArgs
		}
		n, err := g.Check()
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Git 变更检查通过 · %d 份新报告\n", n)
	case "check", "matrix":
		if len(args) != 0 {
			return badArgs
		}
		all, err := compat.ReadAll(repo)
		if err != nil {
			return err
		}
		if name == "matrix" {
			fmt.Fprint(out, compat.Matrix(all))
		} else {
			fmt.Fprintf(out, "报告校验通过 · %d 份\n", len(all))
		}
	default:
		return badArgs
	}
	return nil
}

func scan(args []string, out io.Writer) error {
	f := flags("scan")
	names := f.Bool("names", false, "本机显示文件夹名")
	probe := f.Bool("probe", false, "运行已构建的资源探测器")
	if f.Parse(args) != nil || f.NArg() == 0 {
		return badArgs
	}
	var p *artemis.Prober
	if *probe {
		repo, err := root()
		if err != nil {
			return err
		}
		app, err := playtest.Bundle(repo, revision)
		if err != nil {
			return err
		}
		p, err = playtest.Prober(app)
		if err != nil {
			return err
		}
	}
	result := gamedir.Discover(f.Args())
	counts := make(map[string]int)
	for i, c := range result.Items {
		label := compat.Engine(c)
		counts[label]++
		probe := compat.NoProbe
		if p != nil && c.Archive != "" {
			probe = p.Check(context.Background(), c.Folder)
		}
		fmt.Fprintf(out, "%03d  %-17s  %-12s  未运行", i+1, label, probe)
		if *names {
			fmt.Fprintf(out, "  %q", filepath.Base(c.Folder))
		}
		fmt.Fprintln(out)
	}
	var keys []string
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(out, "%s %d  ", k, counts[k])
	}
	fmt.Fprintf(out, "\n候选 %d · 跳过 %d · 无法读取 %d\n", len(result.Items), result.Skipped, len(result.Problems))
	if len(result.Problems) > 0 {
		return errors.New("部分目录无法读取，结果不完整")
	}
	return nil
}

func demo(out io.Writer) error {
	d, err := os.MkdirTemp("", "komorebi-demo-")
	if err != nil {
		return errors.New("无法建立临时目录")
	}
	defer os.RemoveAll(d)
	for _, item := range []struct{ name, contents string }{
		{"a/scene.pfs", "pf8"}, {"a/story.exe", "MZ"}, {"b/story.exe", "MZ"}, {"b/data.xp3", ""}, {"c/setup.exe", "MZ"},
	} {
		path := filepath.Join(d, item.name)
		if os.MkdirAll(filepath.Dir(path), 0700) != nil || os.WriteFile(path, []byte(item.contents), 0600) != nil {
			return errors.New("无法创建虚构样本")
		}
	}
	fmt.Fprintln(out, "离线演示 · 两份虚构文件头与一个应跳过的安装器")
	return scan([]string{d}, out)
}

func report(repo string, args []string, out io.Writer) error {
	f := flags("report")
	r := compat.Report{Schema: compat.Schema, Revision: revision, Arch: runtime.GOARCH, Probe: compat.NoProbe}
	f.StringVar(&r.ID, "id", "", "公开编号")
	f.StringVar(&r.Edition, "edition", "", "发行版")
	f.StringVar(&r.Language, "lang", "", "实测语言")
	f.StringVar(&r.Patch, "patch", "", "补丁类型")
	f.StringVar(&r.Route, "route", "", "测试路线")
	f.StringVar(&r.Wine, "wine-version", "", "Wine 数字版本")
	f.StringVar(&r.Issue, "issue", "", "主要失败分类")
	pass := f.String("pass", "", "通过的阶段")
	fail := f.String("fail", "", "失败的阶段")
	write := f.Bool("write", false, "创建报告文件")
	probe := f.Bool("probe", false, "仅扫描路线可追加探测")
	if f.Parse(args) != nil || f.NArg() != 1 || f.Arg(0) == "" {
		return badArgs
	}
	if err := r.SetChecks(*pass, *fail); err != nil {
		return err
	}
	if r.Route == "scan" {
		version, err := playtest.Platform()
		if err != nil {
			return err
		}
		r.MacOS = version
		folder, err := filepath.Abs(f.Arg(0))
		if err != nil {
			return errors.New("目录路径有误")
		}
		folder, err = filepath.EvalSymlinks(folder)
		if err != nil {
			return errors.New("无法定位游戏根目录")
		}
		c, err := gamedir.Inspect(folder, "")
		if err != nil {
			return errors.New("无法读取游戏根目录")
		}
		r.Engine = compat.Engine(c)
		r.Evidence = "scan"
		if *probe {
			if c == nil || c.Archive == "" {
				return errors.New("仅 PF8 目录可执行原生探测")
			}
			app, err := playtest.Bundle(repo, revision)
			if err != nil {
				return err
			}
			p, err := playtest.Prober(app)
			if err != nil {
				return err
			}
			r.Probe = p.Check(context.Background(), folder)
		}
	} else {
		if *probe {
			return badArgs
		}
		c, s, err := playtest.Evidence(repo, f.Arg(0), r.Route)
		if err != nil {
			return err
		}
		if s.Extra && r.Patch != "resources" && r.Patch != "mixed" && r.Patch != "official" {
			return errors.New("使用了附加资源，请确认补丁类型")
		}
		r.Revision, r.MacOS, r.Arch = c.Revision, c.MacOS, c.Arch
		r.Engine, r.Probe = c.Engine, c.Probe
		r.Scale = s.Scale
		r.Evidence = "session"
		if s.State == "failed" {
			r.Evidence = "attempt"
		}
	}
	if r.Probe != compat.NoProbe {
		r.Core = artemis.Revision
	}
	data, err := r.Encode()
	if err != nil {
		return err
	}
	if *write {
		path, err := compat.Write(repo, r)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, path)
		return nil
	}
	_, err = out.Write(data)
	return err
}
