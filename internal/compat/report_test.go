package compat

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Lucent-Snow/Komorebi/internal/artemis"
)

// Synthetic values only. No test creates evidence in the checked-out tree.
func fixture() Report {
	r := Report{Schema: Schema, ID: "v999999999", Edition: "trial", Language: "ja", Patch: "none", Revision: strings.Repeat("a", 40), MacOS: "15.1", Arch: "arm64", Engine: "artemis-pf8", Probe: artemis.Recognized, Core: artemis.Revision, Route: "native", Scale: 1, Evidence: "session"}
	_ = r.SetChecks("title,story,text", "")
	return r
}

func TestOutcomes(t *testing.T) {
	r := fixture()
	if err := r.Validate(); err != nil || r.Summary() != "部分验证" {
		t.Fatal(err)
	}
	if err := r.SetChecks(strings.Join(Stages, ","), ""); err != nil || r.Validate() != nil || r.Summary() != "本轮全部通过" {
		t.Fatal("complete")
	}
	r.Checks["movie"] = Failed
	r.Issue = "black-screen"
	if err := r.Validate(); err != nil || r.Summary() != "有失败项" {
		t.Fatal(err)
	}
	r = fixture()
	r.Evidence = "attempt"
	r.Issue = "startup"
	_ = r.SetChecks("", "title")
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	r = fixture()
	r.Route, r.Wine, r.Scale = "wine", "10.2.1", 0
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	r.Route, r.Wine, r.Evidence = "scan", "", "scan"
	_ = r.SetChecks("", "")
	if err := r.Validate(); err != nil || r.Summary() != "未运行" {
		t.Fatal(err)
	}
	r.Engine, r.Probe, r.Core = "undetected", NoProbe, ""
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestRejectFalseClaimsAndIdentifiers(t *testing.T) {
	cases := map[string]func(*Report){
		"invalid id":            func(r *Report) { r.ID = "../v5" },
		"free text":             func(r *Report) { r.ID = "test-title" },
		"revision":              func(r *Report) { r.Revision = "local" },
		"OS":                    func(r *Report) { r.MacOS = "13.2" },
		"patch":                 func(r *Report) { r.Patch = "/tmp/patch" },
		"system name":           func(r *Report) { r.Arch = "machine-name" },
		"edition":               func(r *Report) { r.Edition = "" },
		"language":              func(r *Report) { r.Language = "private" },
		"core":                  func(r *Report) { r.Core = "latest" },
		"engine":                func(r *Report) { r.Engine = "kirikiri-xp3" },
		"native version":        func(r *Report) { r.Wine = "10.0" },
		"no probe":              func(r *Report) { r.Probe = NoProbe; r.Core = "" },
		"resolution":            func(r *Report) { r.Scale = 3 },
		"unsupported route":     func(r *Report) { r.Route = "vm" },
		"attempt cannot pass":   func(r *Report) { r.Evidence = "attempt" },
		"scan cannot play":      func(r *Report) { r.Route = "scan"; r.Scale = 0; r.Evidence = "scan" },
		"missing stage":         func(r *Report) { delete(r.Checks, "audio") },
		"extra stage":           func(r *Report) { r.Checks["path"] = "private" },
		"invalid stage":         func(r *Report) { r.Checks["text"] = "seems fine" },
		"failure without issue": func(r *Report) { r.Checks["input"] = Failed },
		"issue without failure": func(r *Report) { r.Issue = "startup" },
		"untested title":        func(r *Report) { r.Checks["title"] = Unknown },
		"no story":              func(r *Report) { r.Checks["story"] = Unknown },
		"reload before save":    func(r *Report) { r.Checks["reload"] = Passed },
		"wine metadata":         func(r *Report) { r.Route = "wine"; r.Wine = "wine-9"; r.Scale = 0 },
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			r := fixture()
			set(&r)
			if _, err := r.Encode(); err == nil {
				t.Error("accepted invalid report")
			}
			if _, err := PathFor(r); err == nil {
				t.Error("accepted invalid path")
			}
		})
	}
	r := fixture()
	for _, s := range []string{"title,story,title", "title,story,", "input,private", "title"} {
		if err := r.SetChecks(s, "title"); err == nil {
			t.Fatal(s)
		}
	}
}

func TestStrictJSON(t *testing.T) {
	r := fixture()
	data, err := r.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(data); err != nil {
		t.Fatal(err)
	}
	for i, b := range [][]byte{
		bytes.Repeat([]byte(" "), MaxBytes+1), append(bytes.Clone(data), ' '),
		append(bytes.Clone(data), []byte("{}")...),
		bytes.Replace(data, []byte(`"schema"`), []byte(`"Schema"`), 1),
		bytes.Replace(data, []byte(`"schema"`), []byte(`"path":"/private/fake","schema"`), 1),
		bytes.Replace(data, []byte(`"schema"`), []byte(`"schema":1,"schema"`), 1),
		bytes.Replace(data, []byte(`"text"`), []byte(`"text":"fail","text"`), 1),
		bytes.Replace(data, []byte("pass"), []byte(`p\u0061ss`), 1),
	} {
		if _, err := Decode(b); err == nil {
			t.Errorf("accepted variant %d", i)
		}
	}
}

func TestStoreAndFingerprint(t *testing.T) {
	dir := t.TempDir()
	r := fixture()
	path, err := Write(dir, r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Write(dir, r); err == nil {
		t.Fatal("allowed overwrite")
	}
	all, err := ReadAll(dir)
	if err != nil || len(all) != 1 || !strings.Contains(Matrix(all), "部分验证") {
		t.Fatal(err)
	}
	r.Checks["audio"] = Passed
	data, _ := r.Encode()
	if err := os.WriteFile(filepath.Join(dir, path), data, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadAll(dir); err == nil {
		t.Fatal("accepted renamed content")
	}
}

func TestRejectLinksAndUnexpectedFiles(t *testing.T) {
	for _, part := range []string{"compat", Directory, Directory + "/" + fixture().ID} {
		t.Run(part, func(t *testing.T) {
			dir := t.TempDir()
			target := t.TempDir()
			p := filepath.Join(dir, part)
			if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, p); err != nil {
				t.Skip(err)
			}
			if _, err := Write(dir, fixture()); err == nil {
				t.Fatal("followed link")
			}
			if _, err := ReadAll(dir); err == nil {
				t.Fatal("traversed link")
			}
			entries, _ := os.ReadDir(target)
			if len(entries) != 0 {
				t.Fatal("wrote to link target")
			}
		})
	}
	dir := t.TempDir()
	path, err := Write(dir, fixture())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, path), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadAll(dir); err == nil {
		t.Fatal("accepted executable")
	}
}
