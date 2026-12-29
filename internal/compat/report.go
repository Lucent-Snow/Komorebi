// Package compat is the public report contract. It deliberately has no fields
// for game paths, free-form descriptions, device names, timestamps or logs.
package compat

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Lucent-Snow/Komorebi/internal/artemis"
	"github.com/Lucent-Snow/Komorebi/internal/gamedir"
)

const (
	Schema   = 1
	MaxBytes = 4096
	Unknown  = "untested"
	Passed   = "pass"
	Failed   = "fail"
	NoProbe  = "not-run"
)

var (
	idPattern     = regexp.MustCompile(`^(v|steam-|bgm-)[1-9][0-9]{0,9}$`)
	commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
	macVersion    = regexp.MustCompile(`^(1[4-9]|[2-9][0-9])\.(0|[1-9][0-9]?)$`)
	wineVersion   = regexp.MustCompile(`^[1-9][0-9]?\.[0-9]{1,2}(\.[0-9]{1,3})?$`)
	Stages        = []string{"title", "story", "text", "audio", "input", "movie", "fullscreen", "save", "reload", "quit"}
	Editions      = []string{"steam", "retail", "download", "trial", "other"}
	Languages     = []string{"ja", "zh-Hans", "zh-Hant", "en", "other"}
	Patches       = []string{"none", "official", "resources", "exe", "mixed", "other"}
	Issues        = []string{"startup", "crash", "hang", "black-screen", "graphics", "encoding", "translation", "audio", "movie", "input", "fullscreen", "save", "reload", "exit", "performance", "other"}
	engines       = map[string]string{
		"ARTEMIS / PF8": "artemis-pf8", "KiriKiri / XP3": "kirikiri-xp3", "Ren’Py": "renpy",
		"SiglusEngine": "siglus", "RealLive": "reallive", "Unity": "unity", "BGI / Ethornell": "bgi",
		"NScripter": "nscripter", "ONScripter": "onscripter", "Windows": "windows-unknown", "macOS": "mac-app",
	}
)

type Report struct {
	Schema   int               `json:"schema"`
	ID       string            `json:"id"`
	Edition  string            `json:"edition"`
	Language string            `json:"language"`
	Patch    string            `json:"patch"`
	Revision string            `json:"revision"`
	MacOS    string            `json:"macos"`
	Arch     string            `json:"arch"`
	Engine   string            `json:"engine"`
	Probe    string            `json:"probe"`
	Core     string            `json:"core,omitempty"`
	Route    string            `json:"route"`
	Scale    int               `json:"scale,omitempty"`
	Wine     string            `json:"wine,omitempty"`
	Evidence string            `json:"evidence"`
	Checks   map[string]string `json:"checks"`
	Issue    string            `json:"issue,omitempty"`
}

func Engine(c *gamedir.Candidate) string {
	if c == nil {
		return "undetected"
	}
	return engines[c.Engine]
}

func (r *Report) SetChecks(pass, fail string) error {
	r.Checks = make(map[string]string, len(Stages))
	for _, stage := range Stages {
		r.Checks[stage] = Unknown
	}
	for _, list := range []struct{ names, value string }{{pass, Passed}, {fail, Failed}} {
		if list.names == "" {
			continue
		}
		for _, s := range strings.Split(list.names, ",") {
			if r.Checks[s] != Unknown {
				return errors.New("阶段名无效或重复")
			}
			r.Checks[s] = list.value
		}
	}
	return nil
}

func (r Report) Validate() error {
	if r.Schema != Schema || !idPattern.MatchString(r.ID) {
		return errors.New("需要 v、steam- 或 bgm- 开头的公开条目编号")
	}
	if !slices.Contains(Editions, r.Edition) || !slices.Contains(Languages, r.Language) || !slices.Contains(Patches, r.Patch) {
		return errors.New("请确认发行版、语言和补丁类型")
	}
	if !commitPattern.MatchString(r.Revision) || r.Revision == strings.Repeat("0", 40) {
		return errors.New("需要干净的 Git 版本，请用 make app 重新构建")
	}
	if r.Arch != "arm64" || !macVersion.MatchString(r.MacOS) {
		return errors.New("实测报告仅支持 macOS 14 及以上的 Apple Silicon")
	}
	known := r.Engine == "undetected"
	for _, name := range engines {
		if r.Engine == name {
			known = true
		}
	}
	if !known {
		return errors.New("不支持的引擎标签")
	}
	switch r.Probe {
	case NoProbe:
		if r.Core != "" {
			return errors.New("未探测时不得填内核版本")
		}
	case artemis.Recognized, artemis.Rejected, artemis.Failed, artemis.Timeout:
		if r.Engine != "artemis-pf8" || r.Core != artemis.Revision {
			return errors.New("探测结果与引擎或内核版本不符")
		}
	default:
		return errors.New("无效探测结果")
	}
	if len(r.Checks) != len(Stages) {
		return errors.New("阶段数量不符")
	}
	failed, seen := false, false
	for _, stage := range Stages {
		value := r.Checks[stage]
		switch value {
		case Unknown:
			continue
		case Failed:
			failed = true
		case Passed:
		default:
			return errors.New("无效的阶段结果")
		}
		seen = true
		if stage != "title" && stage != "quit" && r.Checks["title"] != Passed {
			return errors.New("测试后续阶段需要先到达标题")
		}
		if slices.Contains([]string{"text", "save", "input", "audio"}, stage) && r.Checks["story"] != Passed {
			return errors.New("正文、输入、声音和存档请在进入剧情后测试")
		}
	}
	if r.Checks["reload"] != Unknown && r.Checks["save"] != Passed {
		return errors.New("读档测试需要先成功保存")
	}
	if failed && !slices.Contains(Issues, r.Issue) || !failed && r.Issue != "" {
		return errors.New("失败时需填写一个问题分类，其他情况留空")
	}
	switch r.Route {
	case "scan":
		if seen || r.Evidence != "scan" || r.Scale != 0 || r.Wine != "" {
			return errors.New("扫描结果不能包含游玩结论或启动参数")
		}
		return nil
	case "native":
		if r.Engine != "artemis-pf8" || r.Probe == NoProbe || r.Wine != "" || (r.Scale != 1 && r.Scale != 2) {
			return errors.New("原生实测需记录 PF8 探测与实际倍率")
		}
	case "wine":
		if !wineVersion.MatchString(r.Wine) || r.Scale != 0 || r.Engine == "undetected" || r.Engine == "mac-app" {
			return errors.New("Wine 路线需要有效的 Windows 主程序和数字版本")
		}
		if r.Engine == "artemis-pf8" && r.Probe == NoProbe {
			return errors.New("PF8 副本应保留原生探测结果")
		}
	default:
		return errors.New("不支持的启动路线")
	}
	if r.Checks["title"] == Unknown {
		return errors.New("实机路线至少需要确认标题是否出现")
	}
	if r.Evidence != "session" && !(r.Evidence == "attempt" && r.Checks["title"] == Failed && r.Checks["quit"] == Unknown) {
		return errors.New("未找到匹配的已结束会话，仅能报告未出现标题的启动失败")
	}
	return nil
}

// Summary is computed, never a manually supplied global compatibility claim.
func (r Report) Summary() string {
	if r.Route == "scan" {
		return "未运行"
	}
	for _, v := range r.Checks {
		if v == Failed {
			return "有失败项"
		}
	}
	for _, v := range r.Checks {
		if v == Unknown {
			return "部分验证"
		}
	}
	return "本轮全部通过"
}

func (r Report) Encode() ([]byte, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	return append(data, '\n'), err
}

// Decode requires byte-for-byte canonical encoding, catching duplicate keys,
// case folding, trailing values and escaped data as well as unknown fields.
func Decode(data []byte) (Report, error) {
	var r Report
	if len(data) > MaxBytes {
		return r, errors.New("报告超过大小限制")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return Report{}, errors.New("报告结构不符合规范")
	}
	canonical, err := r.Encode()
	if err != nil {
		return Report{}, err
	}
	if !bytes.Equal(data, canonical) {
		return Report{}, errors.New("报告不是工具生成的标准格式")
	}
	return r, nil
}

// PathFor hashes only the public JSON. Never hash or publish game data.
func PathFor(r Report) (string, error) {
	data, err := r.Encode()
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(data)
	return fmt.Sprintf("%s/%s-%x.json", r.ID, r.Route, digest[:8]), nil
}
