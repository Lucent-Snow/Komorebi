package main

import (
	"archive/zip"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Lucent-Snow/Komorebi/internal/artemis"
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
		if !info.IsDir() {
			return "", errors.New("目录不可用或包含符号链接")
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
	return err == nil && info.Mode().IsRegular()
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
		return "Wine · Windows"
	case mac:
		return "macOS 应用"
	}
	return "待关联"
}

func (g *Game) alternateSaveDir() string {
	if g.Alternate == "" || g.Prefix == "" || !pathPart(g.Brand) || !pathPart(g.Original) {
		return ""
	}
	users, err := checkedDir(g.Prefix, false, "drive_c", "users")
	if err != nil {
		return ""
	}
	entries, _ := os.ReadDir(users)
	for _, d := range entries {
		if !d.IsDir() {
			continue
		}
		if path, err := checkedDir(users, false, d.Name(), "AppData", "Roaming", g.Brand, g.Original); err == nil {
			return path
		}
	}
	return ""
}

func (g *Game) saveDir(mode string) string {
	if g.Folder == "" {
		return ""
	}
	switch mode {
	case native:
		path, _ := checkedDir(g.Folder, false, "savedata")
		return path
	case wine:
		if path := g.alternateSaveDir(); path != "" {
			return path
		}
		for _, parts := range [][]string{{"savedata"}, {"saves"}, {"save"}, {"game", "saves"}} {
			if path, err := checkedDir(g.wineFolder(), false, parts...); err == nil {
				return path
			}
		}
	}
	return ""
}

// playtest.Start checks the case and clone. Also check the actual in-memory
// paths about to be passed to the child, including any unsaved edits.
func (r Runtime) playtestCommand(g Game, wineBin string) (*exec.Cmd, error) {
	if filepath.Dir(g.Folder) != filepath.Join(filepath.Dir(r.Data), "game") ||
		g.Alternate != "" || g.Prefix != "" || (g.Mode != native && g.Mode != wine) {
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
		if !magic(g.Archive, "pf8") {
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
		if !filepath.IsAbs(wineBin) || !program(wineBin) {
			return nil, errors.New("请先在设置中选择本机的 Wine 程序")
		}
		if !suffix(g.Executable, ".exe") || !pathPart(filepath.Base(g.Executable)) ||
			!gameFile(g.wineFolder(), g.Executable) || !magic(g.Executable, "MZ") {
			return nil, errors.New("请选择游戏根目录内的 Windows 主程序，不能使用符号链接")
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
				prefix, err = checkedDir(r.Data, true, "Wine", "default")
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
	dir := g.saveDir(g.Mode)
	if dir == "" {
		return "", errors.New("尚未检测到这个版本的存档目录")
	}
	source, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer source.Close()
	target := filepath.Join(r.Data, "Backups", g.ID)
	for _, base := range []string{g.Folder, g.Alternate, dir} {
		if base == "" {
			continue
		}
		if rel, err := filepath.Rel(base, target); err != nil || filepath.IsLocal(rel) {
			return "", errors.New("请将备份保存在游戏和存档目录之外")
		}
	}
	dest, err := checkedDir(r.Data, true, "Backups", g.ID)
	if err != nil {
		return "", err
	}
	out := filepath.Join(dest, g.Mode+"-"+now.Format("20060102-150405.000")+".zip")
	err = atomicFile(out, func(dst io.Writer) error {
		z := zip.NewWriter(dst)
		count := 0
		var size int64
		e := fs.WalkDir(source.FS(), ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			size += info.Size()
			count++
			if size > 512<<20 || count > 10000 {
				return errors.New("存档目录超过 512 MB 或 10000 个文件，请在 Finder 中确认内容")
			}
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
			if err != nil || !os.SameFile(info, current) {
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
	return out, err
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
