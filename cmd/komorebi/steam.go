package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/Lucent-Snow/Komorebi/internal/gamedir"
	"github.com/Lucent-Snow/Komorebi/internal/steamlib"
)

const steamOnline = "STEAMCHECK_V1 result=ok reason=verified running=true initialized=true app_match=true logged_on=true subscribed=true\n"

var (
	errSteamClient = errors.New("请打开本机 Steam 并登录拥有本作的账号")
	errSteamFiles  = errors.New("请检查 Windows 版安装清单、主程序和同目录的 Steam 接口")
	errSteamBridge = errors.New("本机 Steam 桥接组件不完整，请检查木漏日兼容环境")
	errSteamPrefix = errors.New("无法使用本作的独立 Wine 环境，请检查目录和磁盘空间")
)

// Only pass a path which can be represented literally on Wine's Z: drive.
// Never quote via a shell, synthesize a steam_appid.txt, or ask Steam to
// relaunch a different installation.
func steamDOS(path string) string {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || len(path) > 4000 ||
		strings.ContainsAny(path, "\\:\"*?<>|") || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return ""
	}
	for _, part := range strings.Split(path, "/") {
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return ""
		}
	}
	return "Z:" + strings.ReplaceAll(path, "/", "\\")
}

func steamRegular(path string) bool {
	st, err := os.Lstat(path)
	return err == nil && gamedir.IsLocalFile(st) && st.Size() > 0 && st.Sys().(*syscall.Stat_t).Nlink == 1
}

func (g Game) steamID() string { return strconv.FormatUint(uint64(g.SteamAppID), 10) }

// Bind an exact, local Windows installation. The installation record is
// independent of the later, live check of the signed-in Steam account.
func (g Game) steamInputs() (bits int, err error) {
	if g.Mode != wine || !g.steamEligible() || g.SteamAppID == 0 || g.SteamAppID > maxSteamAppID ||
		steamDOS(g.Executable) == "" || filepath.Dir(g.Executable) != g.Folder {
		return 0, errSteamFiles
	}
	install, ok := steamlib.FromFolder(g.Folder)
	if !ok || install.AppID != g.SteamAppID {
		return 0, errors.New("本机 Steam 清单与作品不符，请重新关联安装目录")
	}
	if !steamRegular(g.Executable) {
		return 0, errSteamFiles
	}
	bits = peBits(g.Executable)
	name := "steam_api.dll"
	if bits == 64 {
		name = "steam_api64.dll"
	}
	api := filepath.Join(g.Folder, name)
	if bits == 0 || !steamRegular(api) || peBits(api) != bits {
		return 0, errSteamFiles
	}
	if _, err := os.Lstat(filepath.Join(g.Folder, "steam_appid.txt")); !os.IsNotExist(err) {
		return 0, errors.New("游戏目录含独立 AppID 文件，无法确认采用的编号，请核对正式发行版")
	}
	return bits, nil
}

func steamRoot() string { return filepath.Join(defaultPath(), "Runtimes", "steam") }

func macSteamDir() string {
	return filepath.Join(filepath.Dir(defaultPath()), "Steam", "Steam.AppBundle", "Steam", "Contents", "MacOS")
}

type steamPlan struct {
	wine, bridge, client, prefix, home, check, session string
	game                                               Game
}

// Require a fixed local layout. The only link needed in the bridge resolves
// to the same Wine ntdll already loaded by this process.
func (s steamPlan) verifyBridge() error {
	root := filepath.Dir(s.bridge)
	for _, f := range []string{s.wine, filepath.Join(filepath.Dir(s.wine), "wineserver"),
		s.check, s.session, filepath.Join(s.bridge, "x86_64-unix", "lsteamclient.so"),
		filepath.Join(s.bridge, "i386-windows", "lsteamclient.dll"),
		filepath.Join(s.bridge, "x86_64-windows", "lsteamclient.dll")} {
		if steamDOS(f) == "" || !steamRegular(f) || canonical(f) != f {
			return errSteamBridge
		}
	}
	ntdll := filepath.Join(root, "wow32", "lib", "wine", "x86_64-unix", "ntdll.so")
	if !program(s.wine) || !program(filepath.Join(filepath.Dir(s.wine), "wineserver")) ||
		!steamRegular(ntdll) || canonical(ntdll) != ntdll ||
		canonical(filepath.Join(s.bridge, "x86_64-unix", "ntdll.so")) != ntdll {
		return errSteamBridge
	}
	return nil
}

// The default Wine install, custom prefixes and playtest copies are never
// selected here. The Mac-side home is private too, to avoid linking the
// account's real Documents and Desktop into an otherwise new prefix.
func (r Runtime) steamPlan(g Game, runtimeRoot, client string) (steamPlan, error) {
	bits, err := g.steamInputs()
	if err != nil {
		return steamPlan{}, err
	}
	bridge := filepath.Join(runtimeRoot, "steam")
	s := steamPlan{game: g, wine: filepath.Join(runtimeRoot, "wow32", "bin", "wine"), bridge: bridge, client: client,
		check:   filepath.Join(bridge, fmt.Sprintf("steamcheck%d.exe", bits)),
		session: filepath.Join(bridge, "steam-session.exe")}
	if err := s.verifyBridge(); err != nil {
		return steamPlan{}, err
	}
	parent, err := checkedDir(r.Data, true, "Wine")
	if err != nil || canonical(parent) != parent {
		return steamPlan{}, errSteamPrefix
	}
	s.prefix, err = checkedDir(parent, true, g.wineEnvironment())
	if err != nil || steamDOS(s.prefix) == "" {
		return steamPlan{}, errSteamPrefix
	}
	for _, name := range []string{"drive_c", "dosdevices"} {
		if _, err := checkedDir(s.prefix, false, name); err != nil && !os.IsNotExist(err) {
			return steamPlan{}, errSteamPrefix
		}
	}
	for name, target := range map[string]string{"c:": filepath.Join(s.prefix, "drive_c"), "z:": "/"} {
		device := filepath.Join(s.prefix, "dosdevices", name)
		if _, err := os.Lstat(device); !os.IsNotExist(err) && (err != nil || canonical(device) != target) {
			return steamPlan{}, errSteamPrefix
		}
	}
	s.home, err = checkedDir(s.prefix, true, ".home")
	if err != nil {
		return steamPlan{}, errSteamPrefix
	}
	for _, name := range []string{"tmp", "cache", "config", "share"} {
		if _, err := checkedDir(s.home, true, name); err != nil {
			return steamPlan{}, errSteamPrefix
		}
	}
	return s, nil
}

func (s steamPlan) command(ctx context.Context, probe bool) *exec.Cmd {
	target := s.game.Executable
	if probe {
		target = s.check
	}
	cmd := exec.CommandContext(ctx, s.wine, steamDOS(s.session), steamDOS(target))
	cmd.Dir = s.bridge
	locale := s.game.wineLocale()
	// Construct a minimal environment instead of letting an unrelated
	// shortcut, shell or parent Steam session override the selected AppID.
	cmd.Env = []string{
		"PATH=" + filepath.Dir(s.wine) + ":/usr/bin:/bin:/usr/sbin:/sbin",
		"HOME=" + s.home, "TMPDIR=" + filepath.Join(s.home, "tmp") + "/",
		"XDG_CACHE_HOME=" + filepath.Join(s.home, "cache"),
		"XDG_CONFIG_HOME=" + filepath.Join(s.home, "config"),
		"XDG_DATA_HOME=" + filepath.Join(s.home, "share"),
		"LANG=" + locale, "LC_ALL=" + locale,
		"WINEPREFIX=" + s.prefix, "WINEDLLPATH=" + s.bridge,
		"WINEDLLOVERRIDES=winemenubuilder.exe,winebrowser.exe,iexplore.exe=",
		"GRAPHICS_BACKEND=wine", "WINEDEBUG=-all,err+all",
		"STEAM_COMPAT_CLIENT_INSTALL_PATH=" + s.client,
		"SteamAppId=" + s.game.steamID(), "SteamGameId=" + s.game.steamID(),
	}
	if probe {
		cmd.Env = append(cmd.Env, "KOMOREBI_STEAM_API_DIR="+steamDOS(s.game.Folder))
	}
	return cmd
}

// Keep diagnostics bounded. No free-form output, account details or error
// text from the client are retained or displayed.
type steamReply struct {
	line     [256]byte
	n        int
	overflow bool
}

func (r *steamReply) Write(b []byte) (int, error) {
	n := copy(r.line[r.n:], b)
	r.n += n
	if n < len(b) {
		r.overflow = true
	}
	return len(b), nil
}

func (r steamReply) check(code int) error {
	if !r.overflow && code == 0 && bytes.Equal(r.line[:r.n], []byte(steamOnline)) {
		return nil
	}
	if code == 123 {
		return errors.New("本作已有 Steam 会话，请先退出再重试")
	}
	if !r.overflow {
		text := string(r.line[:r.n])
		switch {
		case code == 1 && strings.HasPrefix(text, "STEAMCHECK_V1 result=denied reason=not_subscribed "):
			return errors.New("当前 Steam 账号没有返回本作许可，请核对登录账号")
		case strings.Contains(text, " reason=not_logged_on "), strings.Contains(text, " reason=no_client "), strings.Contains(text, " reason=not_running "):
			return errSteamClient
		case strings.Contains(text, " reason=missing_version "), strings.Contains(text, " reason=missing_export "), strings.Contains(text, " reason=version_mismatch "):
			return errors.New("这版 Steam 接口暂不支持连接检查")
		case strings.Contains(text, " reason=app_mismatch "):
			return errors.New("Steam 返回了不同的 AppID，已取消启动")
		}
	}
	return errors.New("未能确认 Steam 连接与许可，请检查客户端和游戏版本")
}

func (s steamPlan) verifyAccess(ctx context.Context) error {
	var reply steamReply
	cmd := s.command(ctx, true)
	cmd.Stdout = &reply
	cmd.WaitDelay = 400 * time.Millisecond
	err := cmd.Run()
	if ctx.Err() != nil {
		return errors.New("Steam 检查超时，请确认本机 Steam 已登录后重试")
	}
	if cmd.ProcessState == nil {
		return errSteamBridge
	}
	// Some Wine services retain a pipe until idle. An exit code and the
	// complete protocol line from the actual checker are both mandatory.
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState.Success() {
		return errSteamBridge
	}
	return reply.check(cmd.ProcessState.ExitCode())
}

// Runs only on an explicit check or confirmed launch, off the UI thread.
func (r Runtime) steamCommand(g Game) (*exec.Cmd, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client := macSteamDir()
	if err := verifyMacSteam(ctx, client); err != nil {
		return nil, err
	}
	s, err := r.steamPlan(g, filepath.Dir(steamRoot()), client)
	if err != nil {
		return nil, err
	}
	if err = s.verifyAccess(ctx); err != nil {
		return nil, err
	}
	// A cold start may take several seconds. Re-read the current binding
	// before handing off and keep the game outside the diagnostic timeout.
	if bits, err := g.steamInputs(); err != nil || filepath.Base(s.check) != fmt.Sprintf("steamcheck%d.exe", bits) {
		return nil, errSteamFiles
	}
	return s.command(context.Background(), false), nil
}

// Observe only this exact, private launch. A game can hand off to another
// process. Waiting is cancellable and never signals that process or its server.
func (r Runtime) steamObserver(ctx context.Context, g Game, cmd *exec.Cmd) (*exec.Cmd, error) {
	root := steamRoot()
	bin := wine32Path()
	prefix, err := checkedDir(r.Data, false, "Wine", g.wineEnvironment())
	if err != nil || !g.steamEligible() || g.Mode != wine || g.SteamAppID == 0 || g.SteamAppID > maxSteamAppID ||
		cmd.Dir != root || cmd.Path != bin || steamDOS(g.Executable) == "" ||
		!slices.Equal(cmd.Args, []string{bin, steamDOS(filepath.Join(root, "steam-session.exe")), steamDOS(g.Executable)}) ||
		!slices.Contains(cmd.Environ(), "WINEPREFIX="+prefix) {
		return nil, errWineWaitUnavailable
	}
	server := wineServerSibling(bin, g.Folder)
	if server == "" {
		return nil, errWineWaitUnavailable
	}
	observer := exec.CommandContext(ctx, server, "-w")
	observer.Dir = filepath.Dir(server)
	observer.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "HOME=" + filepath.Join(prefix, ".home"), "WINEPREFIX=" + prefix}
	return observer, nil
}
