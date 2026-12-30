package steamlib

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Steam writes a quoted subset of KeyValues. Walk only one root and keep
// no document tree: in particular, never collect owner or user settings.
type vdf struct{ rest string }

func (p *vdf) space() {
	for {
		p.rest = strings.TrimLeft(p.rest, " \t\r\n")
		if !strings.HasPrefix(p.rest, "//") {
			return
		}
		_, p.rest, _ = strings.Cut(p.rest, "\n")
	}
}

func (p *vdf) take(ch byte) bool {
	p.space()
	if len(p.rest) == 0 || p.rest[0] != ch {
		return false
	}
	p.rest = p.rest[1:]
	return true
}

func (p *vdf) quoted() (string, bool) {
	if !p.take('"') {
		return "", false
	}
	var b strings.Builder
	for {
		i := strings.IndexAny(p.rest, "\\\"\r\n")
		if i < 0 {
			return "", false
		}
		chunk, ch := p.rest[:i], p.rest[i]
		p.rest = p.rest[i+1:]
		if ch == '"' {
			if b.Len() == 0 {
				return chunk, true
			}
			b.WriteString(chunk)
			return b.String(), true
		}
		if ch != '\\' || len(p.rest) == 0 || (p.rest[0] != '"' && p.rest[0] != '\\') {
			return "", false
		}
		b.WriteString(chunk)
		b.WriteByte(p.rest[0])
		p.rest = p.rest[1:]
	}
}

type visitor func(keys []string, value string, object bool) bool

func (p *vdf) object(keys []string, visit visitor) bool {
	if len(keys) >= 16 {
		return false
	}
	for !p.take('}') {
		key, ok := p.quoted()
		if !ok || key == "" {
			return false
		}
		path := append(keys, strings.ToLower(key))
		if p.take('{') {
			if !visit(path, "", true) || !p.object(path, visit) {
				return false
			}
		} else if value, ok := p.quoted(); !ok || !visit(path, value, false) {
			return false
		}
	}
	return true
}

func parse(text, root string, visit visitor) bool {
	if !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 {
		return false
	}
	p := vdf{strings.TrimPrefix(text, "\uFEFF")}
	name, ok := p.quoted()
	if !ok || !strings.EqualFold(name, root) || !p.take('{') || !p.object(make([]string, 0, 16), visit) {
		return false
	}
	p.space()
	return p.rest == ""
}

func appID(s string) uint32 {
	if s == "" || len(s) > 10 || s[0] == '0' {
		return 0
	}
	id, err := strconv.ParseUint(s, 10, 31)
	if err != nil {
		return 0
	}
	return uint32(id)
}

func manifest(text string, id uint32) (title, dir string, ok bool) {
	fields := map[string]string{}
	ok = parse(text, "AppState", func(k []string, v string, object bool) bool {
		if len(k) == 1 {
			switch k[0] {
			case "appid", "installdir", "name", "stateflags":
				if _, exists := fields[k[0]]; exists || object {
					return false
				}
				fields[k[0]] = v
			}
		}
		return true
	})
	title, dir = fields["name"], fields["installdir"]
	flags, err := strconv.ParseUint(fields["stateflags"], 10, 32)
	const uninstalled, fullyInstalled = 1, 4
	if !ok || id == 0 || appID(fields["appid"]) != id || err != nil || flags&(uninstalled|fullyInstalled) != fullyInstalled ||
		strings.TrimSpace(title) == "" || len(title) > 1024 || strings.IndexFunc(title, unicode.IsControl) >= 0 ||
		dir == "" || len(dir) > 255 || dir == "." || dir == ".." ||
		strings.ContainsAny(dir, "/\\:") || strings.IndexFunc(dir, unicode.IsControl) >= 0 {
		return "", "", false
	}
	return strings.Clone(title), dir, true
}

type library struct {
	path string
	apps map[uint32]bool
}

// The old format uses "1" "/path"; current clients store a path and
// an apps index in each numbered object. Ignore unrelated metadata.
func libraries(text string) ([]*library, bool) {
	var libs []*library
	byKey := map[string]*library{}
	ok := parse(text, "libraryfolders", func(k []string, v string, object bool) bool {
		if k[0] != "0" && appID(k[0]) == 0 {
			return true
		}
		l := byKey[k[0]]
		switch {
		case len(k) == 1:
			if l != nil || len(libs) >= 64 {
				return false
			}
			l = &library{path: v}
			byKey[k[0]] = l
			libs = append(libs, l)
		case len(k) == 2 && k[1] == "path":
			if object || v == "" || l.path != "" {
				return false
			}
			l.path = v
		case len(k) == 2 && k[1] == "apps":
			if !object || l.apps != nil {
				return false
			}
			l.apps = map[uint32]bool{}
		case len(k) == 3 && k[1] == "apps":
			id := appID(k[2])
			if id == 0 || object || l.apps[id] {
				return false
			}
			l.apps[id] = true
		}
		return true
	})
	return libs, ok
}
