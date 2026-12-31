/*
 * @Author: LinkLeong link@icewhale.com
 * @Date: 2021-12-20 14:15:46
 * @LastEditors: LinkLeong
 * @LastEditTime: 2022-07-04 16:18:23
 * @FilePath: /CasaOS/service/file.go
 * @Description:
 * @Website: https://www.casaos.io
 * Copyright (c) 2022 by icewhale, All Rights Reserved.
 */
package service

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/file"
	"github.com/moby/sys/mountinfo"
	"go.uber.org/zap"
)

// The copies and moves the user started run one after another. API handlers,
// the copy itself, the progress check and the notifier all use the queue at
// once, so it is only reachable through the functions below.
var (
	opMu    sync.Mutex
	opQueue []fileOperation
)

type fileOperation struct {
	id      string
	started bool
	model.FileOperate
}

// AddFileOperation puts op at the end of the queue and reports whether it is
// the only one, in which case the caller has to start it.
func AddFileOperation(id string, op model.FileOperate) bool {
	opMu.Lock()
	defer opMu.Unlock()
	opQueue = append(opQueue, fileOperation{id: id, FileOperate: op})
	return len(opQueue) == 1
}

// CancelFileOperation takes an operation, or with id "0" all of them, out of
// the queue. One that is already running still runs to its end.
func CancelFileOperation(id string) {
	opMu.Lock()
	defer opMu.Unlock()
	opQueue = slices.DeleteFunc(opQueue, func(op fileOperation) bool { return id == "0" || op.id == id })
}

// FileOperations returns a copy of the queue.
func FileOperations() []fileOperation {
	opMu.Lock()
	defer opMu.Unlock()
	ops := slices.Clone(opQueue)
	for i := range ops {
		ops[i].Item = slices.Clone(ops[i].Item)
	}
	return ops
}

// updateFileOperation changes the queued operation id, if it is still there.
func updateFileOperation(id string, change func(op *fileOperation)) {
	opMu.Lock()
	defer opMu.Unlock()
	for i := range opQueue {
		if opQueue[i].id == id {
			change(&opQueue[i])
		}
	}
}

// takeFinishedFileOperations removes the finished operations from the queue.
func takeFinishedFileOperations() []fileOperation {
	opMu.Lock()
	defer opMu.Unlock()
	var finished []fileOperation
	opQueue = slices.DeleteFunc(opQueue, func(op fileOperation) bool {
		if op.Finished {
			finished = append(finished, op)
		}
		return op.Finished
	})
	return finished
}

type reader struct {
	ctx context.Context
	r   io.Reader
}

// NewReader wraps an io.Reader to handle context cancellation.
//
// Context state is checked BEFORE every Read.
func NewReader(ctx context.Context, r io.Reader) io.Reader {
	if r, ok := r.(*reader); ok && ctx == r.ctx {
		return r
	}
	return &reader{ctx: ctx, r: r}
}

func (r *reader) Read(p []byte) (n int, err error) {
	select {
	case <-r.ctx.Done():
		return 0, r.ctx.Err()
	default:
		return r.r.Read(p)
	}
}

type writer struct {
	ctx context.Context
	w   io.Writer
}

type copier struct {
	writer
}

func NewWriter(ctx context.Context, w io.Writer) io.Writer {
	if w, ok := w.(*copier); ok && ctx == w.ctx {
		return w
	}
	return &copier{writer{ctx: ctx, w: w}}
}

// Write implements io.Writer, but with context awareness.
func (w *writer) Write(p []byte) (n int, err error) {
	select {
	case <-w.ctx.Done():
		return 0, w.ctx.Err()
	default:
		return w.w.Write(p)
	}
}

// runFileOperation copies or moves every item of op.
func runFileOperation(op fileOperation) {
	for i, v := range op.Item {
		var err error
		switch op.Type {
		case "copy":
			err = file.CopyDir(v.From, op.To, op.Style)
		case "move":
			target := filepath.Join(op.To, filepath.Base(v.From))
			if !file.CheckNotExist(target) {
				if op.Style == "skip" {
					updateFileOperation(op.id, func(op *fileOperation) { op.Item[i].Finished = true })
					continue
				}
				if err = os.RemoveAll(target); err != nil {
					break
				}
			}
			// The source goes only once all of it has been copied: with a
			// full disk or an unreadable file it has to stay.
			if err = file.CopyDir(v.From, op.To, op.Style); err == nil {
				err = os.RemoveAll(v.From)
			}
		}
		if err != nil {
			logger.Error("file operation failed", zap.String("type", op.Type), zap.String("from", v.From), zap.String("to", op.To), zap.Error(err))
		}
	}
}

// ExecOpFile starts the first operation in the queue, unless it already runs.
func ExecOpFile() {
	opMu.Lock()
	if len(opQueue) == 0 || opQueue[0].started {
		opMu.Unlock()
		return
	}
	opQueue[0].started = true
	op := opQueue[0]
	op.Item = slices.Clone(op.Item)
	opMu.Unlock()

	// Tracked, so a shutdown waits for the copy or move (#33).
	platform.Go(context.Background(), "file operation", func(context.Context) {
		runFileOperation(op)
		updateFileOperation(op.id, func(op *fileOperation) { op.Finished = true })
	})
}

// CheckFileStatus keeps the progress of the running operation up to date
// until the queue is empty.
func CheckFileStatus() {
	for {
		ops := FileOperations()
		if len(ops) == 0 {
			return
		}
		for _, op := range ops {
			if op.started && !op.Finished {
				checkProgress(op)
			}
		}
		time.Sleep(time.Second * 3)
	}
}

func checkProgress(op fileOperation) {
	sizes := make([]int64, len(op.Item))
	for i, item := range op.Item {
		if item.Finished {
			sizes[i] = item.ProcessedSize
			continue
		}
		size, err := file.GetFileOrDirSize(filepath.Join(op.To, filepath.Base(item.From)))
		if err == nil {
			sizes[i] = size
		}
	}
	updateFileOperation(op.id, func(op *fileOperation) {
		op.ProcessedSize = 0
		for i := range op.Item {
			op.Item[i].ProcessedSize = sizes[i]
			op.Item[i].Finished = op.Item[i].Finished || sizes[i] == op.Item[i].Size
			op.ProcessedSize += sizes[i]
		}
	})
}

func IsMounted(path string) bool {
	mounted, _ := mountinfo.Mounted(path)
	if mounted {
		return true
	}
	connections := MyService.Connections().GetConnectionsList()
	for _, v := range connections {
		if v.MountPoint == path {
			return true
		}
	}
	return false
}
