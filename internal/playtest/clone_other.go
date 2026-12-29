//go:build !darwin || !arm64 || !cgo

package playtest

import "errors"

func cloneFile(src, dst string) error {
	return errors.New("实测需要 Apple Silicon Mac 和开启 cgo 的构建")
}
