// Package playtest creates private, disposable game copies and records which
// runtime the launcher actually attempted. It neither uploads nor plays games.
package playtest

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/Lucent-Snow/Komorebi/internal/artemis"
	"github.com/Lucent-Snow/Komorebi/internal/compat"
	"github.com/Lucent-Snow/Komorebi/internal/gamedir"
)

const App = "build/Komorebi.app"

var caseID = regexp.MustCompile("^[a-f0-9]{12}$")

type Case struct {
	Revision, MacOS, Arch, Engine, Probe, GameID string
}

type Session struct {
	GameID, Route, State string
	Scale                int
	Extra                bool
}

func Platform() (string, error) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return "", errors.New("实测仅支持 Apple Silicon Mac，其他平台可用 scan")
	}
	data, err := exec.Command("/usr/bin/sw_vers", "-productVersion").Output()
	names := strings.Split(strings.TrimSpace(string(data)), ".")
	if err != nil || len(names) < 2 {
		return "", errors.New("无法确认 macOS 版本")
	}
	return strings.Join(names[:2], "."), nil
}

func Bundle(repo, revision string) (string, error) {
	app := filepath.Join(repo, App)
	data, err := os.ReadFile(filepath.Join(app, "Contents/Resources/REVISION"))
	if err != nil || strings.TrimSpace(string(data)) != revision {
		return "", errors.New("工具与应用构建不匹配，请重新运行 make app")
	}
	if exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", app).Run() != nil {
		return "", errors.New("应用签名校验失败，请重新运行 make app")
	}
	return app, nil
}

func Prober(app string) (*artemis.Prober, error) {
	return artemis.New(filepath.Join(app, "Contents/Helpers/KomorebiPlayer"), filepath.Join(app, "Contents/Resources/Art3m1s", artemis.Name))
}

func cloneTree(src, dest string) error {
	// Guard against accidentally cloning the repository, home or an ancestor
	// of the destination. Both paths are absolute and physically resolved.
	if rel, err := filepath.Rel(src, dest); err != nil || rel == "." || filepath.IsLocal(rel) {
		return errors.New("请选择单部游戏目录，不可包含测试仓库")
	}
	n := 0
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		n++
		if err != nil || n > 250000 {
			return errors.New("目录过大或无权读取")
		}
		rel, err := filepath.Rel(src, path)
		if err != nil || !filepath.IsLocal(rel) {
			return errors.New("游戏目录不完整")
		}
		target := filepath.Join(dest, rel)
		if d.IsDir() {
			if err := os.Mkdir(target, 0700); err != nil {
				return errors.New("无法创建副本目录")
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return errors.New("游戏目录包含链接或特殊文件，已停止")
		}
		if err := cloneFile(path, target); err != nil {
			return err
		}
		if st, err := os.Lstat(target); err != nil || !st.Mode().IsRegular() {
			return errors.New("拒绝非普通文件副本")
		}
		return nil
	})
}

func privateDir(repo, id string, create bool) (string, error) {
	if !caseID.MatchString(id) {
		return "", errors.New("测试编号应为 12 位小写十六进制")
	}
	dir := repo
	for _, part := range []string{".local", "plays", id} {
		dir = filepath.Join(dir, part)
		if create {
			if err := os.Mkdir(dir, 0700); err != nil && (part == id || !os.IsExist(err)) {
				return "", errors.New("无法建立测试目录")
			}
		}
		if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
			return "", errors.New("未找到测试目录或遇到符号链接")
		}
	}
	return dir, nil
}

// Prepare explicitly imports the clone and runs the normal resource probe.
// It does not choose or launch an executable from the selected directory.
func Prepare(repo, revision, source string) (string, Case, error) {
	var c Case
	version, err := Platform()
	if err != nil {
		return "", c, err
	}
	app, err := Bundle(repo, revision)
	if err != nil {
		return "", c, err
	}
	src, err := filepath.Abs(source)
	if err != nil || source == "" {
		return "", c, errors.New("请选择一部已解压游戏的根目录")
	}
	src, err = filepath.EvalSymlinks(src)
	if err != nil {
		return "", c, errors.New("找不到游戏目录")
	}
	candidate, err := gamedir.Inspect(src, "")
	if err != nil || candidate == nil || candidate.Application != "" {
		return "", c, errors.New("请直接选择含 PF8 或 Windows 主程序的单部游戏根目录")
	}
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", c, errors.New("无法生成测试编号")
	}
	id := hex.EncodeToString(b[:])
	dir, err := privateDir(repo, id, true)
	if err != nil {
		return "", c, err
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(dir)
		}
	}()
	// The folder's original basename breaks ties between multiple .exe
	// candidates. Keep it private, and preserve the launcher's selection.
	container := filepath.Join(dir, "game")
	if err = os.Mkdir(container, 0700); err != nil {
		return "", c, errors.New("无法建立实测副本目录")
	}
	clone := filepath.Join(container, filepath.Base(src))
	profile := filepath.Join(dir, "profile")
	if err = cloneTree(src, clone); err != nil {
		return "", c, err
	}
	cmd := exec.Command(filepath.Join(app, "Contents/MacOS/Komorebi"), "-profile", profile, "-local", clone)
	if cmd.Run() != nil {
		return "", c, errors.New("副本导入失败，原件未改动")
	}
	var lib struct {
		Games []struct{ ID, Folder, Engine, Probe, Executable, Archive string }
	}
	data, err := os.ReadFile(filepath.Join(profile, "library.json"))
	if err != nil || json.Unmarshal(data, &lib) != nil || len(lib.Games) != 1 || lib.Games[0].Folder != clone {
		return "", c, errors.New("测试库记录不匹配")
	}
	g := lib.Games[0]
	if g.Engine != candidate.Engine || g.ID == "" ||
		filepath.Base(g.Executable) != filepath.Base(candidate.Executable) ||
		filepath.Base(g.Archive) != filepath.Base(candidate.Archive) {
		return "", c, errors.New("导入前后识别结果不同")
	}
	probe := g.Probe
	if probe == "" {
		probe = compat.NoProbe
	}
	c = Case{Revision: revision, MacOS: version, Arch: runtime.GOARCH, Engine: compat.Engine(candidate), Probe: probe, GameID: g.ID}
	data, err = json.Marshal(c)
	if err != nil || os.WriteFile(filepath.Join(dir, "case.json"), data, 0600) != nil {
		return "", Case{}, errors.New("不能保存本地测试信息")
	}
	keep = true
	return id, c, nil
}

func Read(repo, id string) (string, Case, error) {
	var c Case
	dir, err := privateDir(repo, id, false)
	if err != nil {
		return "", c, err
	}
	for _, part := range []string{"game", "profile"} {
		if st, e := os.Lstat(filepath.Join(dir, part)); e != nil || !st.IsDir() {
			return "", c, errors.New("测试目录已移动或包含链接")
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, "case.json"))
	if err != nil || json.Unmarshal(b, &c) != nil || c.GameID == "" {
		return "", c, errors.New("无法读取本次测试")
	}
	if c.Arch == "" {
		// The initial format predated this field. Prepare was arm64-only.
		c.Arch = "arm64"
	}
	return dir, c, nil
}

func Open(repo, revision, id string) error {
	dir, c, err := Read(repo, id)
	if err != nil {
		return err
	}
	v, err := Platform()
	if err != nil || v != c.MacOS || c.Arch != runtime.GOARCH || revision != c.Revision {
		return errors.New("系统或应用版本有变，请重新 prepare")
	}
	app, err := Bundle(repo, revision)
	if err != nil {
		return err
	}
	if exec.Command("/usr/bin/open", "-n", app, "--args", "-profile", filepath.Join(dir, "profile"), "-playtest").Run() != nil {
		return errors.New("无法打开实测资料库")
	}
	return nil
}

// Start is called only by an explicitly opened test profile. Store each
// route separately so a Wine comparison cannot overwrite the native record.
func Start(profile, gameID, folder, mode string, double, extra bool) (Session, error) {
	dir := filepath.Dir(profile)
	data, err := os.ReadFile(filepath.Join(dir, "case.json"))
	var c Case
	if err != nil || json.Unmarshal(data, &c) != nil || gameID == "" || gameID != c.GameID ||
		filepath.Join(dir, "game") != filepath.Dir(folder) || !caseID.MatchString(filepath.Base(dir)) {
		return Session{}, errors.New("实测模式仅允许启动此编号的游戏副本")
	}
	entries, err := os.ReadDir(filepath.Join(dir, "game"))
	if err != nil || len(entries) != 1 || !entries[0].IsDir() || entries[0].Name() != filepath.Base(folder) {
		return Session{}, errors.New("测试目录已更改，请重新建立副本")
	}
	s := Session{GameID: gameID, State: "running"}
	switch mode {
	case "core":
		s.Route = "native"
		s.Scale = 1
		if double {
			s.Scale = 2
		}
		s.Extra = extra
	case "wine":
		s.Route = "wine"
	default:
		return Session{}, errors.New("实测仅支持原生内核与 Wine")
	}
	return s, s.save(profile)
}

func (s Session) save(profile string) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(profile, ".session-")
	if err != nil {
		return errors.New("无法记录本次启动")
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(b)
	closeErr := temp.Close()
	if err != nil || closeErr != nil || os.Rename(temp.Name(), filepath.Join(profile, s.Route+".json")) != nil {
		return errors.New("无法记录本次启动")
	}
	return nil
}

func (s Session) Finish(profile string, started bool) error {
	if started {
		s.State = "ended"
	} else {
		s.State = "failed"
	}
	return s.save(profile)
}

func Evidence(repo, id, route string) (Case, Session, error) {
	if route != "native" && route != "wine" {
		return Case{}, Session{}, errors.New("选择 native 或 wine")
	}
	dir, c, err := Read(repo, id)
	if err != nil {
		return Case{}, Session{}, err
	}
	var s Session
	b, err := os.ReadFile(filepath.Join(dir, "profile", route+".json"))
	if err != nil || json.Unmarshal(b, &s) != nil || s.GameID != c.GameID || s.Route != route {
		return Case{}, Session{}, fmt.Errorf("此编号没有 %s 启动记录", route)
	}
	if s.State != "ended" && s.State != "failed" {
		return Case{}, Session{}, errors.New("请先正常结束本轮启动，无法使用中断的记录")
	}
	return c, s, nil
}
