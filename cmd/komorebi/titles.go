package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var works []Work
var validArtID = regexp.MustCompile("^[1-9][0-9]{0,9}$")

// loadTitles reads an optional offline alias list once, before the GUI starts.
func loadTitles(dir string) ([]Work, error) {
	data, err := os.ReadFile(filepath.Join(dir, "titles.local.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []Work
	if json.Unmarshal(data, &list) != nil {
		return nil, fmt.Errorf("无法读取 titles.local.json")
	}
	seen := map[string]bool{}
	for _, w := range list {
		if !validArtID.MatchString(w.ID) || seen[w.ID] || strings.TrimSpace(w.Title) == "" {
			return nil, fmt.Errorf("titles.local.json 中的编号或标题无效")
		}
		seen[w.ID] = true
	}
	return list, nil
}
