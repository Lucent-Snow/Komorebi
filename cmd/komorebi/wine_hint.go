package main

// More specific failures take precedence over follow-up loader and SEH errors.
const (
	wineException = iota + 1
	wineGraphics
	wineDependency
	wineMFC
)

// Require both markers in order on one line. The final space denotes a word
// boundary, including the end of stderr.
var wineSignals = [...]struct {
	kind            int
	source, failure string
}{
	{wineMFC, "err:module:import_dll library mfc42.dll ", " not found "},
	{wineDependency, "err:module:import_dll library ", " not found "},
	{wineDependency, "err:module:loader_init importing dlls ", " failed "},
	{wineGraphics, "basicdrawdevice:", " faild to create direct3d9 device "},
	{wineGraphics, "basicdrawdevice:", " failed to create direct3d9 device "},
	{wineException, "err:seh:ntraiseexception ", " unable to dispatch exception "},
	{wineException, "err:seh:", " unhandled exception "},
}

// wineHint is a single command's stderr writer. Only match positions survive
// Write. No line buffer, filenames or input slices are kept.
type wineHint struct {
	best           int
	inWord, quoted bool
	line           [len(wineSignals)]wineMatch
}

type wineMatch struct {
	armed bool
	n     int
}

func (m *wineMatch) match(text string, b byte) bool {
	if text[m.n] != b {
		m.n = 0
	}
	if text[m.n] == b {
		m.n++
	}
	if m.n != len(text) {
		return false
	}
	m.n = 0
	return true
}

func (h *wineHint) Write(p []byte) (int, error) {
	for _, b := range p {
		if h.best == wineMFC {
			break
		}
		eol := b == '\r' || b == '\n'
		switch {
		case eol:
			h.quoted = false
			b = ' '
		case b == '"':
			h.quoted = !h.quoted
		case h.quoted:
			continue // A quoted path may itself contain a failure marker.
		case b >= 'A' && b <= 'Z':
			b += 'a' - 'A'
		case b == '\t':
			b = ' '
		}
		for i := range wineSignals {
			r := &wineSignals[i]
			if r.kind <= h.best {
				continue
			}
			m := &h.line[i]
			if !m.armed {
				if h.inWord && m.n == 0 || !m.match(r.source, b) {
					continue
				}
				m.armed = true
			}
			c := b
			if m.n == len(r.failure)-1 && (c == '.' || c == ',' || c == ':') {
				c = ' '
			}
			if m.match(r.failure, c) {
				h.best = r.kind
			}
		}
		h.inWord = b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '_'
		if eol {
			h.line = [len(wineSignals)]wineMatch{}
		}
	}
	return len(p), nil
}

// Call only after Cmd.Wait. Finish an unterminated line on a copy.
func (h wineHint) message() string {
	h.Write([]byte{'\n'})
	switch h.best {
	case wineMFC:
		return "缺少 MFC42，请确认 Wine 环境中有与游戏匹配且获授权的微软运行库"
	case wineDependency:
		return "Wine 加载依赖失败，请核对游戏文件和所需运行库"
	case wineGraphics:
		return "无法创建 Direct3D 9 设备，请检查 Wine 的图形兼容设置"
	case wineException:
		return "Wine 遇到未处理异常，请核对游戏主程序和 Wine 版本"
	}
	return ""
}
