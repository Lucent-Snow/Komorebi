package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

var errProfileBusy = errors.New("此游戏库正在使用，请先关闭对应书架或等待导入完成")

// Both GUI and CLI writers hold the directory open from before loading until
// their last save. The directory survives atomic replacement of library.json.
func lockProfile(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errProfileBusy
		}
		return nil, fmt.Errorf("无法锁定游戏库目录：%w", err)
	}
	return f, nil
}
