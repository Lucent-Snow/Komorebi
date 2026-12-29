package main

import (
	"context"
	"fmt"
)

// A job owns its context until the final window update. Only the UI thread
// touches App state or commits the worker's private batch to the library.
type scanJob struct {
	ctx    context.Context
	cancel context.CancelFunc
}

func (a *App) beginScan() *scanJob {
	ctx, cancel := context.WithCancel(context.Background())
	a.scanJob = &scanJob{ctx, cancel}
	a.busy = "正在识别…"
	return a.scanJob
}

func (a *App) scanning() bool { return a.scanJob != nil }

func (a *App) canCancelScan() bool {
	return a.scanning() && a.scanJob.ctx.Err() == nil
}

func (a *App) cancelScan() {
	if a.canCancelScan() {
		a.scanJob.cancel()
		a.busy = "正在取消…"
	}
}

func (a *App) scanProgress(job *scanJob, done, total int) {
	if a.scanJob == job && a.canCancelScan() {
		a.busy = fmt.Sprintf("探测 %d/%d", done, total)
	}
}

func (a *App) finishScan(job *scanJob, result Scan, target string) {
	if a.scanJob != job {
		return
	}
	a.scanJob = nil
	a.busy = ""
	// Cancellation may arrive after the worker queued this callback.
	if job.ctx.Err() != nil {
		a.message = "已取消识别"
		return
	}
	job.cancel()
	a.integrate(result, target)
}
