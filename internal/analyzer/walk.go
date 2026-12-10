package analyzer

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/MPCodeWriter21/digo-tui/internal/filters"
)

const (
	progressEveryEntries = 512
	progressEveryPeriod  = 100 * time.Millisecond
	maxWorkers           = 256
)

// Walk scans Root concurrently and calls Visit for every entry that passes the
// filters. Visit is called from one goroutine, so it needs no locking. Visit
// errors stop the walk. Path errors are collected in Result.Errors and do not
// stop the walk. A context cancellation returns the partial result and
// context.Canceled.
func Walk(ctx context.Context, opts Options) (Result, error) {
	var result Result

	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if opts.MaxDepth < 0 {
		return result, errors.New("max depth must be zero or greater")
	}
	if opts.MinFileSize < 0 {
		return result, errors.New("minimum file size must be zero or greater")
	}

	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return result, fmt.Errorf("resolve root: %w", err)
	}
	root = filepath.Clean(root)

	info, err := os.Stat(root)
	if err != nil {
		return result, fmt.Errorf("stat root: %w", err)
	}
	if !info.IsDir() {
		return result, fmt.Errorf("root %s is not a directory", root)
	}

	workers := opts.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	if workers > maxWorkers {
		workers = maxWorkers
	}

	walkCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	walker := &walker{
		root:    root,
		options: opts,
		visited: newVisitedSet(),
	}
	if opts.FollowSymlinks {
		realRoot, evalErr := filepath.EvalSymlinks(root)
		if evalErr == nil {
			walker.visited.mark(realRoot)
		} else {
			walker.visited.mark(root)
		}
	}

	queue := newDirQueue()
	queue.push(dirTask{path: root, depth: 0})

	messages := make(chan message, 256)
	var workersDone sync.WaitGroup
	for i := 0; i < workers; i++ {
		workersDone.Add(1)
		go walker.work(walkCtx, queue, messages, &workersDone)
	}

	go func() {
		workersDone.Wait()
		close(messages)
	}()

	stopCancelWatch := make(chan struct{})
	go func() {
		select {
		case <-walkCtx.Done():
			queue.close()
		case <-stopCancelWatch:
		}
	}()
	defer close(stopCancelWatch)

	var (
		visitErr    error
		currentPath string
		lastCount   int64
		lastUpdate  = time.Now()
	)

	emitProgress := func(force bool) {
		if opts.Progress == nil {
			return
		}
		if !force &&
			result.Entries-lastCount < progressEveryEntries &&
			time.Since(lastUpdate) < progressEveryPeriod {
			return
		}
		opts.Progress(Progress{
			Entries:     result.Entries,
			Files:       result.Files,
			Directories: result.Directories,
			Symlinks:    result.Symlinks,
			Other:       result.Other,
			Bytes:       result.Bytes,
			Errors:      len(result.Errors),
			CurrentPath: currentPath,
		})
		lastCount = result.Entries
		lastUpdate = time.Now()
	}

	for msg := range messages {
		if walkCtx.Err() != nil || visitErr != nil {
			continue
		}
		if msg.pathError != nil {
			result.Errors = append(result.Errors, *msg.pathError)
			currentPath = msg.pathError.Path
			emitProgress(false)
			continue
		}
		if msg.entry == nil {
			continue
		}

		entry := *msg.entry
		currentPath = entry.Path
		result.Entries++
		switch entry.Kind {
		case KindFile:
			result.Files++
			result.Bytes += entry.Size
		case KindDirectory:
			result.Directories++
		case KindSymlink:
			result.Symlinks++
		default:
			result.Other++
		}

		if opts.Visit != nil {
			if err := opts.Visit(entry); err != nil {
				visitErr = err
				cancel()
				continue
			}
		}
		emitProgress(false)
	}

	emitProgress(true)

	if visitErr != nil {
		return result, visitErr
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	return result, nil
}

type message struct {
	entry     *Entry
	pathError *PathError
}

type walker struct {
	root    string
	options Options
	visited *visitedSet
}

func (w *walker) work(ctx context.Context, queue *dirQueue, messages chan<- message, done *sync.WaitGroup) {
	defer done.Done()

	for {
		task, ok := queue.pop()
		if !ok {
			return
		}
		w.processDir(ctx, task, queue, messages)
		queue.done()
	}
}

func (w *walker) processDir(ctx context.Context, task dirTask, queue *dirQueue, messages chan<- message) {
	if ctx.Err() != nil {
		return
	}

	entries, err := os.ReadDir(task.path)
	if err != nil {
		w.report(ctx, messages, &PathError{Op: "readdir", Path: task.path, Err: err})
		return
	}

	for _, dirEntry := range entries {
		if ctx.Err() != nil {
			return
		}

		childDepth := task.depth + 1
		if w.options.MaxDepth > 0 && childDepth > w.options.MaxDepth {
			continue
		}

		path := filepath.Join(task.path, dirEntry.Name())
		info, err := dirEntry.Info()
		if err != nil {
			w.report(ctx, messages, &PathError{Op: "stat", Path: path, Err: err})
			continue
		}

		kind := kindOf(info)
		effective := info
		linkTarget := ""
		linkBroken := false

		if kind == KindSymlink {
			linkTarget, err = os.Readlink(path)
			if err != nil {
				w.report(ctx, messages, &PathError{Op: "readlink", Path: path, Err: err})
			}

			targetInfo, targetErr := os.Stat(path)
			if targetErr != nil {
				linkBroken = true
			} else if w.options.FollowSymlinks {
				kind = kindOf(targetInfo)
				effective = targetInfo
			}
		}

		entry := Entry{
			Path:       path,
			RelPath:    w.relative(path),
			Name:       dirEntry.Name(),
			Kind:       kind,
			Size:       effective.Size(),
			Mode:       effective.Mode(),
			ModTime:    effective.ModTime(),
			LinkTarget: linkTarget,
			LinkBroken: linkBroken,
		}
		if w.options.TrackFileIdentity {
			entry.fileInfo = effective
		}

		target := filters.Target{
			Path:    entry.Path,
			RelPath: entry.RelPath,
			Size:    entry.Size,
			ModTime: entry.ModTime,
			IsDir:   entry.Kind == KindDirectory,
		}

		if entry.Kind == KindDirectory {
			if w.options.Filters.Prunes(target) {
				continue
			}
			if w.options.Filters.Allows(target) && !w.send(ctx, messages, &entry) {
				return
			}
			if w.options.MaxDepth > 0 && childDepth >= w.options.MaxDepth {
				continue
			}
			if !w.canDescend(ctx, path, messages) {
				continue
			}
			if !queue.push(dirTask{path: path, depth: task.depth + 1}) {
				return
			}
			continue
		}

		if !w.options.Filters.Allows(target) {
			continue
		}
		if entry.Kind == KindFile && entry.Size < w.options.MinFileSize {
			continue
		}
		if !w.send(ctx, messages, &entry) {
			return
		}
	}
}

func (w *walker) canDescend(ctx context.Context, path string, messages chan<- message) bool {
	if !w.options.FollowSymlinks {
		return true
	}
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		w.report(ctx, messages, &PathError{Op: "resolve", Path: path, Err: err})
		return false
	}
	realPath, err = filepath.Abs(realPath)
	if err != nil {
		w.report(ctx, messages, &PathError{Op: "resolve", Path: path, Err: err})
		return false
	}
	return w.visited.mark(filepath.Clean(realPath))
}

func (w *walker) send(ctx context.Context, messages chan<- message, entry *Entry) bool {
	select {
	case messages <- message{entry: entry}:
		return true
	case <-ctx.Done():
		return false
	}
}

func (w *walker) report(ctx context.Context, messages chan<- message, pathError *PathError) {
	select {
	case messages <- message{pathError: pathError}:
	case <-ctx.Done():
	}
}

func (w *walker) relative(path string) string {
	relative, err := filepath.Rel(w.root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(relative)
}

func kindOf(info fs.FileInfo) Kind {
	mode := info.Mode()
	switch {
	case mode.IsRegular():
		return KindFile
	case mode.IsDir():
		return KindDirectory
	case mode&fs.ModeSymlink != 0:
		return KindSymlink
	default:
		return KindOther
	}
}

type visitedSet struct {
	mu   sync.Mutex
	seen map[string]struct{}
}

func newVisitedSet() *visitedSet {
	return &visitedSet{seen: make(map[string]struct{})}
}

func (v *visitedSet) mark(path string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, ok := v.seen[path]; ok {
		return false
	}
	v.seen[path] = struct{}{}
	return true
}
