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
	"slices"
	"strings"
	"sync"

	"github.com/Lucent-Snow/Komorebi/internal/artemis"
	"github.com/Lucent-Snow/Komorebi/internal/compat"
	"github.com/Lucent-Snow/Komorebi/internal/gamedir"
	"github.com/Lucent-Snow/Komorebi/internal/savepaths"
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
	CaseID, RunID        string `json:",omitempty"`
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

func checkEntry(d fs.DirEntry) error {
	info, err := d.Info()
	if err != nil || gamedir.IsDataless(info) {
		return errors.New("无法读取游戏文件，请确认目录已完整下载")
	}
	if d.Type() != info.Mode().Type() || (!info.IsDir() && !info.Mode().IsRegular()) {
		return errors.New("游戏目录包含链接或特殊文件，已停止")
	}
	return nil
}

func cloneTree(src, dest string, fresh bool) error {
	if err := savepaths.CheckDestination(dest, src); err != nil {
		return err
	}
	n := 0
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		n++
		if err != nil || n > 250000 {
			return errors.New("目录过大或无权读取")
		}
		if err := checkEntry(d); err != nil {
			return err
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
			// Validate the directory itself, but never enumerate or clone old
			// slots in a fresh copy. Reopening a case never runs this step.
			if fresh && savepaths.EmptyOnFresh(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if err := cloneFile(path, target); err != nil {
			return err
		}
		if st, err := os.Lstat(target); err != nil || !st.Mode().IsRegular() || gamedir.IsDataless(st) {
			return errors.New("无法确认副本文件已完整下载")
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
		if st, err := os.Lstat(dir); err != nil || !st.IsDir() || gamedir.IsDataless(st) {
			return "", errors.New("未找到测试目录或遇到符号链接")
		}
	}
	return dir, nil
}

// Prepare explicitly imports the clone and runs the normal resource probe.
// With fresh set, known save directories start empty in the new copy.
// It does not choose or launch an executable from the selected directory.
func Prepare(repo, revision, source string, fresh bool) (string, Case, error) {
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
	if err := savepaths.CheckDestination(filepath.Join(repo, ".local", "plays"), src); err != nil {
		return "", c, err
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
	if err = cloneTree(src, clone, fresh); err != nil {
		return "", c, err
	}
	cmd := exec.Command(filepath.Join(app, "Contents/MacOS/Komorebi"), "-profile", profile, "-local", clone)
	if cmd.Run() != nil {
		return "", c, errors.New("副本导入失败，原件未改动")
	}
	var lib struct {
		Games []struct{ ID, Folder, Engine, Probe, Executable, Archive string }
	}
	if !readRecord(filepath.Join(profile, "library.json"), &lib) || len(lib.Games) != 1 || lib.Games[0].Folder != clone {
		return "", c, errors.New("测试库记录不匹配")
	}
	g := lib.Games[0]
	clonePath := func(path string) string {
		if path == "" {
			return ""
		}
		return filepath.Join(clone, filepath.Base(path))
	}
	if g.Engine != candidate.Engine || g.ID == "" ||
		g.Executable != clonePath(candidate.Executable) || g.Archive != clonePath(candidate.Archive) {
		return "", c, errors.New("导入前后识别结果不同")
	}
	probe := g.Probe
	if probe == "" {
		probe = compat.NoProbe
	}
	c = Case{Revision: revision, MacOS: version, Arch: runtime.GOARCH, Engine: compat.Engine(candidate), Probe: probe, GameID: g.ID}
	data, err := json.Marshal(c)
	if err != nil || os.WriteFile(filepath.Join(dir, "case.json"), data, 0600) != nil {
		return "", Case{}, errors.New("不能保存本地测试信息")
	}
	keep = true
	return id, c, nil
}

// Private case, one-game import and route records are small local JSON files.
func readRecord(path string, value any) bool {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 64<<10 || gamedir.IsDataless(st) {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && json.Unmarshal(data, value) == nil
}

func Read(repo, id string) (string, Case, error) {
	var c Case
	dir, err := privateDir(repo, id, false)
	if err != nil {
		return "", c, err
	}
	for _, part := range []string{"game", "profile"} {
		if st, e := os.Lstat(filepath.Join(dir, part)); e != nil || !st.IsDir() || gamedir.IsDataless(st) {
			return "", c, errors.New("测试目录已移动或包含链接")
		}
	}
	if !readRecord(filepath.Join(dir, "case.json"), &c) || c.GameID == "" {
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

func checkProfile(profile, gameID string) (string, error) {
	dir := filepath.Dir(profile)
	repo := filepath.Join(dir, "..", "..", "..")
	checked, c, err := Read(repo, filepath.Base(dir))
	if err != nil || profile != filepath.Join(checked, "profile") || gameID != c.GameID {
		return "", errors.New("实测模式仅允许启动此编号的游戏副本")
	}
	return dir, nil
}

// PreparedProfile distinguishes a completed case from the initial import,
// which must run before Prepare can write case.json.
func PreparedProfile(profile string) bool {
	dir := filepath.Dir(profile)
	plays := filepath.Dir(dir)
	if filepath.Base(profile) != "profile" || !caseID.MatchString(filepath.Base(dir)) ||
		filepath.Base(plays) != "plays" || filepath.Base(filepath.Dir(plays)) != ".local" {
		return false
	}
	_, err := os.Lstat(filepath.Join(dir, "case.json"))
	return !os.IsNotExist(err)
}

// ValidateCopy also guards the save menu. Its input is the live association,
// not the path read at startup, and it never opens the supplied game folder.
func ValidateCopy(profile, gameID, folder string) error {
	dir, err := checkProfile(profile, gameID)
	if err != nil {
		return err
	}
	container := filepath.Join(dir, "game")
	entries, err := os.ReadDir(container)
	entries = slices.DeleteFunc(entries, func(d fs.DirEntry) bool {
		return d.Name() == ".DS_Store" && d.Type().IsRegular()
	})
	if err != nil || len(entries) != 1 || !entries[0].IsDir() ||
		filepath.Join(container, entries[0].Name()) != folder || checkEntry(entries[0]) != nil {
		return errors.New("测试目录已更改，请重新建立副本")
	}
	return nil
}

// On relaunch, a replaced save directory or slot could point at an original.
// Check the known save locations without walking the entire game again.
func checkSaves(folder string) error {
	dirs, err := savepaths.Playtest(folder)
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
			if err != nil {
				return errors.New("无法检查副本存档")
			}
			st, err := d.Info()
			if err != nil {
				return errors.New("无法检查副本存档")
			}
			return savepaths.CheckEntry(st)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// The launcher holds a single-instance lock per profile. Serialize its start
// and exit callbacks so checking and replacing the latest run is one operation.
var sessionMu sync.Mutex

// Pending is consulted on reopening a test shelf. Checking both routes keeps
// a still-running Wine child from racing a native launch or a save backup.
func Pending(profile, gameID string) (Session, error) {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	dir, err := checkProfile(profile, gameID)
	if err != nil {
		return Session{}, err
	}
	return pendingLocked(dir, gameID)
}

func pendingLocked(dir, gameID string) (Session, error) {
	for _, route := range []string{"native", "wine"} {
		if _, err := os.Lstat(filepath.Join(dir, "profile", route+".json")); os.IsNotExist(err) {
			continue
		}
		s, err := readSession(dir, gameID, route)
		if err != nil {
			return Session{}, err
		}
		switch s.State {
		case "running":
			return s, nil
		case "ended", "failed", "interrupted":
		default:
			return Session{}, errors.New("无法确认上次实测状态，请重新建立副本")
		}
	}
	return Session{}, nil
}

// Start is called only by an explicitly opened test profile. Store each
// route separately so a Wine comparison cannot overwrite the native record.
func Start(profile, gameID, folder, mode string, double, extra bool) (Session, error) {
	if err := ValidateCopy(profile, gameID, folder); err != nil {
		return Session{}, err
	}
	dir := filepath.Dir(profile)
	s := Session{GameID: gameID, CaseID: filepath.Base(dir), RunID: rand.Text(), State: "running"}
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
	if err := checkSaves(folder); err != nil {
		return Session{}, err
	}
	sessionMu.Lock()
	defer sessionMu.Unlock()
	if pending, err := pendingLocked(dir, gameID); err != nil {
		return Session{}, err
	} else if pending.State == "running" {
		return Session{}, errors.New("请先确认上次启动的游戏已经退出")
	}
	if err := s.save(profile); err != nil {
		return Session{}, err
	}
	return s, nil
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
		return s.close(profile, "ended")
	}
	return s.close(profile, "failed")
}

// A manual unlock after an interruption is never reporting evidence.
func (s Session) Acknowledge(profile string) error {
	return s.close(profile, "interrupted")
}

func (s Session) close(profile, state string) error {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	dir, err := checkProfile(profile, s.GameID)
	if err != nil {
		return err
	}
	latest, err := readSession(dir, s.GameID, s.Route)
	if err != nil || s.RunID == "" && state != "interrupted" || s.State != "running" || latest != s {
		return errors.New("启动记录已更改，无法写入本次退出结果")
	}
	s.State = state
	return s.save(profile)
}

func readSession(dir, gameID, route string) (Session, error) {
	if route != "native" && route != "wine" {
		return Session{}, errors.New("选择 native 或 wine")
	}
	var s Session
	if !readRecord(filepath.Join(dir, "profile", route+".json"), &s) || s.GameID != gameID || s.Route != route {
		return Session{}, fmt.Errorf("此编号没有 %s 启动记录", route)
	}
	// Older private records have neither ID. Keep finished evidence readable.
	legacy := s.CaseID == "" && s.RunID == ""
	if !legacy && (s.CaseID != filepath.Base(dir) || s.RunID == "") {
		return Session{}, errors.New("启动记录与测试编号不符")
	}
	if route == "native" && s.Scale != 1 && s.Scale != 2 || route == "wine" && (s.Scale != 0 || s.Extra) {
		return Session{}, errors.New("启动参数与实测路线不符")
	}
	return s, nil
}

func Evidence(repo, id, route string) (Case, Session, error) {
	dir, c, err := Read(repo, id)
	if err != nil {
		return Case{}, Session{}, err
	}
	s, err := readSession(dir, c.GameID, route)
	if err != nil {
		return Case{}, Session{}, err
	}
	if s.State != "ended" && s.State != "failed" {
		return Case{}, Session{}, errors.New("请先正常结束本轮启动，无法使用中断的记录")
	}
	return c, s, nil
}
