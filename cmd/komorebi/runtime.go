package main

import (
	"archive/zip"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Lucent-Snow/Komorebi/internal/artemis"
	"github.com/Lucent-Snow/Komorebi/internal/gamedir"
	"github.com/Lucent-Snow/Komorebi/internal/savepaths"
)

type Runtime struct{ Player, Core, Data string }

func runtimeFor(exe, dir string) Runtime {
	base := filepath.Dir(filepath.Dir(exe))
	return Runtime{filepath.Join(base, "Helpers", "KomorebiPlayer"), filepath.Join(base, "Resources", "Art3m1s", artemis.Name), dir}
}

func (r Runtime) verify() error { return artemis.Verify(r.Player, r.Core) }

// The empty setting preserves the original locale of existing libraries.
var wineLocales = []struct{ Value, Label string }{
	{"", "简体中文"},
	{"ja_JP.UTF-8", "日语"},
	{"en_US.UTF-8", "英语"},
}

func (g Game) wineLocale() string {
	if g.Alternate == "" && g.WineLocale != "" {
		for _, option := range wineLocales {
			if g.WineLocale == option.Value {
				return option.Value
			}
		}
	}
	return "zh_CN.UTF-8"
}

func wine32Path() string {
	return filepath.Join(defaultPath(), "Runtimes", "wow32", "bin", "wine")
}

func (g Game) wineEnvironment() string {
	if g.SteamAppID != 0 {
		return "steam-" + g.steamID()
	}
	if g.Wine32 {
		return "wow32"
	}
	return "default"
}

// Read only the DOS header and PE signature, machine and optional header magic.
func isI386(path string) bool { return peBits(path) == 32 }

func peBits(path string) int {
	file, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer file.Close()
	var dos [64]byte
	var pe [26]byte
	if _, err = file.ReadAt(dos[:], 0); err != nil || string(dos[:2]) != "MZ" {
		return 0
	}
	offset := int64(binary.LittleEndian.Uint32(dos[60:]))
	if offset < 64 {
		return 0
	}
	_, err = file.ReadAt(pe[:], offset)
	if err != nil || string(pe[:4]) != "PE\x00\x00" {
		return 0
	}
	machine, magic := binary.LittleEndian.Uint16(pe[4:]), binary.LittleEndian.Uint16(pe[24:])
	switch {
	case machine == 0x14c && magic == 0x10b:
		return 32
	case machine == 0x8664 && magic == 0x20b:
		return 64
	}
	return 0
}

func pathPart(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\\:\x00")
}

// Check each component below the selected root before descending into it.
// In particular, a linked Wine or Backups directory must not redirect writes.
func checkedDir(root string, create bool, parts ...string) (string, error) {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root {
		return "", errors.New("需要有效的绝对目录")
	}
	for {
		if create {
			if err := os.MkdirAll(root, 0700); err != nil {
				return "", err
			}
		}
		info, err := os.Lstat(root)
		if err != nil {
			return "", err
		}
		if !info.IsDir() || gamedir.IsDataless(info) {
			return "", errors.New("目录不可用，请检查链接与下载状态")
		}
		if len(parts) == 0 {
			return root, nil
		}
		if !pathPart(parts[0]) {
			return "", errors.New("无效的目录名")
		}
		root = filepath.Join(root, parts[0])
		parts = parts[1:]
	}
}

func gameFile(folder, path string) bool {
	if filepath.Clean(path) != path || filepath.Dir(path) != folder {
		return false
	}
	if _, err := checkedDir(folder, false); err != nil {
		return false
	}
	info, err := os.Lstat(path)
	return err == nil && gamedir.IsLocalFile(info)
}

func (g *Game) modeTitle(mode string) string {
	switch mode {
	case native:
		if g.Alternate != "" {
			return "原生 · 日文"
		}
		return "原生 · ShinkiEMU"
	case wine:
		if g.Alternate != "" {
			return "Wine · 中文"
		}
		if g.Wine32 {
			return "Wine · 32 位兼容"
		}
		return "Wine · Windows"
	case mac:
		return "macOS 应用"
	}
	return "待关联"
}

func (g *Game) alternateSaveDirs() []string {
	if g.Alternate == "" || g.Prefix == "" || !pathPart(g.Brand) || !pathPart(g.Original) {
		return nil
	}
	users, err := checkedDir(g.Prefix, false, "drive_c", "users")
	if err != nil {
		return nil
	}
	var result []string
	entries, _ := os.ReadDir(users)
	for _, d := range entries {
		if !d.IsDir() {
			continue
		}
		if path, err := checkedDir(users, false, d.Name(), "AppData", "Roaming", g.Brand, g.Original); err == nil {
			result = append(result, path)
		}
	}
	return result
}

// Ordering is for display only. Never infer which save a player intended.
func (g *Game) saveDirs(mode string) []string {
	if g.Folder == "" || (mode != native && mode != wine) {
		return nil
	}
	folder := g.Folder
	var roaming []string
	if mode == wine {
		folder = g.wineFolder()
		roaming = g.alternateSaveDirs()
	}
	local, _ := savepaths.Local(folder, mode == wine)
	result := roaming
	for _, path := range local {
		if !slices.ContainsFunc(roaming, func(other string) bool { return sameFile(path, other) }) {
			result = append(result, path)
		}
	}
	return result
}

func (g *Game) saveDir(mode string) string {
	if dirs := g.saveDirs(mode); len(dirs) == 1 {
		return dirs[0]
	}
	return ""
}

// playtest.Start checks the case and clone. Also check the actual in-memory
// paths about to be passed to the child, including any unsaved edits.
func (r Runtime) playtestCommand(g Game, wineBin string) (*exec.Cmd, error) {
	if filepath.Dir(g.Folder) != filepath.Join(filepath.Dir(r.Data), "game") ||
		g.SteamAppID != 0 || g.Wine32 || g.Alternate != "" || g.Prefix != "" || (g.Mode != native && g.Mode != wine) {
		return nil, errors.New("实测仅可使用当前副本和独立的默认运行环境")
	}
	if g.Mode == native && (!gameFile(g.Folder, g.Archive) || (g.ExtraArchive != "" && !gameFile(g.Folder, g.ExtraArchive))) {
		return nil, errors.New("实测资源须位于副本根目录，且不能是符号链接")
	}
	return r.command(g, wineBin)
}

func (r Runtime) command(g Game, wineBin string) (*exec.Cmd, error) {
	if !g.files() {
		return nil, errors.New("原来的游戏文件已移动或不可用，请重新关联目录")
	}
	var cmd *exec.Cmd
	switch g.Mode {
	case native:
		if err := r.verify(); err != nil {
			return nil, err
		}
		if !gamedir.HasHeader(g.Archive, "pf8") {
			return nil, errors.New("找不到完整的 PF8 资源，请检查游戏目录")
		}
		if !sameFile(filepath.Dir(g.Archive), g.Folder) {
			return nil, errors.New("基础资源文件须放在游戏根目录")
		}
		scale := "1"
		if g.DoubleResolution {
			scale = "2"
		}
		patch := ""
		if g.ExtraArchive != "" {
			if !sameFile(filepath.Dir(g.ExtraArchive), g.Folder) || !regular(g.ExtraArchive) || sameFile(g.Archive, g.ExtraArchive) {
				return nil, errors.New("附加资源已移动，请重新选择或清除")
			}
			patch = filepath.Base(g.ExtraArchive)
		}
		cmd = exec.Command(r.Player, r.Core, g.Folder, g.Title, scale, filepath.Base(g.Archive), patch)
		cmd.Dir = g.Folder
	case wine:
		if g.SteamAppID != 0 {
			return r.steamCommand(g)
		}
		if g.Wine32 {
			if g.Prefix != "" || g.Alternate != "" {
				return nil, errors.New("自定义环境不能切换到 32 位兼容模式")
			}
			dir, err := checkedDir(defaultPath(), false, "Runtimes", "wow32", "bin")
			wineBin = wine32Path()
			if err != nil || !gameFile(dir, wineBin) || !program(wineBin) {
				return nil, errors.New("未安装 32 位兼容环境，请在编辑资料里关闭 32 位兼容")
			}
		}
		if !filepath.IsAbs(wineBin) || !program(wineBin) {
			return nil, errors.New("请先在设置中选择本机的 Wine 程序")
		}
		if !suffix(g.Executable, ".exe") || !pathPart(filepath.Base(g.Executable)) ||
			!gameFile(g.wineFolder(), g.Executable) || !gamedir.HasHeader(g.Executable, "MZ") {
			return nil, errors.New("请选择游戏根目录内的 Windows 主程序，不能使用符号链接")
		}
		if g.Wine32 && !isI386(g.Executable) {
			return nil, errors.New("请选择 32 位 x86 主程序，或在编辑资料里关闭 32 位兼容")
		}
		prefix := g.Prefix
		if g.Alternate != "" {
			devices, err := checkedDir(prefix, false, "dosdevices")
			if err != nil || !sameFile(filepath.Join(devices, "t:"), g.Alternate) {
				return nil, errors.New("中文版本的 T 盘映射或游戏文件已更改，请检查兼容环境")
			}
			cmd = exec.Command(wineBin, "explorer", "/desktop=Komorebi,1280x800", `T:\`+filepath.Base(g.Executable))
		} else {
			var err error
			if prefix == "" {
				prefix, err = checkedDir(r.Data, true, "Wine", g.wineEnvironment())
			} else {
				prefix, err = checkedDir(prefix, true)
			}
			if err != nil {
				return nil, err
			}
			cmd = exec.Command(wineBin, g.Executable)
		}
		cmd.Dir = g.wineFolder()
		locale := g.wineLocale()
		cmd.Env = append(cmd.Environ(), "WINEPREFIX="+prefix, "LC_ALL="+locale, "LANG="+locale, "GRAPHICS_BACKEND=wine")
	case mac:
		if !suffix(g.Application, ".app") || !filepath.IsAbs(g.Application) {
			return nil, errors.New("无效的 macOS 应用")
		}
		cmd = exec.Command("/usr/bin/open", "-W", g.Application)
	default:
		return nil, errors.New("请先选择启动方式")
	}
	return cmd, nil
}

// Keep backups outside the game folder. Only regular, physically contained files
// are included. No restoration or deletion is done by the launcher.
func (r Runtime) backup(g Game, now time.Time) (string, error) {
	dirs := r.saveDirs(g)
	switch len(dirs) {
	case 0:
		return "", errors.New("尚未检测到这个版本的存档目录")
	case 1:
		if r.roamingLabel(dirs[0]) != "" {
			return "", errors.New("请先在存档菜单核对 Wine 存档位置")
		}
		return r.backupAt(g, dirs[0], now)
	default:
		return "", errors.New("检测到多个存档目录，请先选择要备份的位置")
	}
}

func (r Runtime) backupAt(g Game, dir string, now time.Time) (string, error) {
	// A menu choice may be stale. Rebuild the allowlist before opening it.
	dirs := r.saveDirs(g)
	if !pathPart(g.ID) || !slices.Contains(dirs, dir) {
		return "", errors.New("请选择当前版本可用的存档目录")
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || gamedir.IsDataless(info) {
		return "", errors.New("存档目录不可用，请检查链接与下载状态")
	}
	source, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer source.Close()
	if current, err := source.Stat("."); err != nil || !os.SameFile(info, current) {
		return "", errors.New("存档目录已改变，请重新选择")
	}
	target := filepath.Join(r.Data, "Backups", g.ID)
	// Protect unselected save locations as well, including other Wine users.
	for _, base := range []string{g.Folder, g.Alternate} {
		if base == "" {
			continue
		}
		// Moving an inactive edition must not block backups of a remaining one.
		if rel, err := filepath.Rel(base, target); err != nil || filepath.IsLocal(rel) {
			return "", errors.New("请将备份保存在游戏和存档目录之外")
		}
		if _, err := os.Lstat(base); !os.IsNotExist(err) {
			dirs = append(dirs, base)
		}
	}
	if err := savepaths.CheckDestination(target, dirs...); err != nil {
		return "", err
	}
	dest, err := checkedDir(r.Data, true, "Backups", g.ID)
	if err != nil {
		return "", err
	}
	label := "roaming"
	if filepath.Dir(dir) == g.Folder || filepath.Dir(dir) == g.Alternate {
		label = filepath.Base(dir)
	} else if strings.EqualFold(filepath.Base(dir), "saves") && strings.EqualFold(filepath.Base(filepath.Dir(dir)), "game") {
		label = "game-saves"
	}
	stem := g.Mode + "-" + now.Format("20060102-150405.000") + "-" + label
	return writeBackup(dest, stem, func(dst io.Writer) error {
		z := zip.NewWriter(dst)
		count := 0
		var size int64
		e := fs.WalkDir(source.FS(), ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if err := savepaths.CheckEntry(info); err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			count++
			if info.Size() > 512<<20-size || count > 10000 {
				return errors.New("存档目录超过 512 MB 或 10000 个文件，请在 Finder 中确认内容")
			}
			size += info.Size()
			h, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			h.Name = path
			h.Method = zip.Deflate
			w, err := z.CreateHeader(h)
			if err != nil {
				return err
			}
			file, err := source.Open(filepath.FromSlash(path))
			if err != nil {
				return err
			}
			defer file.Close()
			current, err := file.Stat()
			if err != nil || !os.SameFile(info, current) || savepaths.CheckEntry(current) != nil || current.Size() != info.Size() {
				return errors.New("备份期间存档文件已改变，请重试")
			}
			_, err = io.CopyN(w, file, info.Size())
			return err
		})
		if e != nil {
			return e
		}
		if count == 0 {
			return errors.New("暂时没有可备份的存档")
		}
		return z.Close()
	})
}

// Publish only a complete ZIP. Linking our own temporary file is atomic and
// fails on an existing name, including aliases on case-insensitive volumes.
func writeBackup(dest, stem string, write func(io.Writer) error) (string, error) {
	root, err := os.OpenRoot(dest)
	if err != nil {
		return "", err
	}
	defer root.Close()
	tmp := ".backup-" + rand.Text()
	file, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	defer root.Remove(tmp)
	if err = write(file); err == nil {
		err = file.Sync()
	}
	if e := file.Close(); err == nil {
		err = e
	}
	if err != nil {
		return "", err
	}
	name := stem + ".zip"
	for n := 2; ; n++ {
		err := root.Link(tmp, name)
		if err == nil {
			return filepath.Join(dest, name), nil
		}
		if !os.IsExist(err) {
			return "", err
		}
		name = stem + "-" + strconv.Itoa(n) + ".zip"
	}
}

func wineProgram(path string) string {
	if !filepath.IsAbs(path) {
		return ""
	}
	if suffix(path, ".app") {
		// Prefer a bundled CLI to the macOS entry point, which may just open a GUI.
		for _, dir := range []string{"Contents/Resources/wine/bin", "Contents/SharedSupport/CrossOver/bin", "Contents/MacOS"} {
			for _, name := range []string{"wine", "wine64"} {
				if f := filepath.Join(path, dir, name); program(f) {
					return f
				}
			}
		}
		return ""
	}
	switch strings.ToLower(filepath.Base(path)) {
	case "wine", "wine32", "wine64", "wine-stable", "wine-devel", "wine-staging":
		if program(path) {
			return path
		}
	}
	return ""
}
