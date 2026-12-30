// Command steamlist prints local installation metadata for an explicit Steam root.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/Lucent-Snow/Komorebi/internal/steamlib"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "用法：steamlist <包含 steamapps 的库根目录绝对路径>")
		os.Exit(2)
	}
	items, err := steamlib.Scan(os.Args[1])
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(items)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
