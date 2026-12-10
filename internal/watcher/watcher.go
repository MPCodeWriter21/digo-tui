// Package watcher reports changes in a single directory.
package watcher

import (
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// DefaultDebounce is the quiet period that coalesces a burst of filesystem
// events, such as the temporary files written by many editors, into one signal.
const DefaultDebounce = 250 * time.Millisecond

// Watcher watches one directory and reports a coalesced change signal.
// Subdirectories are not watched.
type Watcher struct {
	events chan struct{}
	raw    *fsnotify.Watcher
	done   chan struct{}
	once   sync.Once
}

// New starts watching dir. Changes are debounced by debounce; a non-positive
// value uses DefaultDebounce. The caller must Close the watcher.
func New(dir string, debounce time.Duration) (*Watcher, error) {
	raw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if err := raw.Add(dir); err != nil {
		_ = raw.Close()
		return nil, err
	}
	if debounce <= 0 {
		debounce = DefaultDebounce
	}

	watcher := &Watcher{
		events: make(chan struct{}, 1),
		raw:    raw,
		done:   make(chan struct{}),
	}
	go watcher.loop(debounce)
	return watcher, nil
}

// Events reports coalesced changes. The channel closes when the watcher stops.
func (w *Watcher) Events() <-chan struct{} {
	return w.events
}

// Close stops the watcher. It is safe to call more than once.
func (w *Watcher) Close() error {
	var err error
	w.once.Do(func() {
		close(w.done)
		err = w.raw.Close()
	})
	return err
}

func (w *Watcher) loop(debounce time.Duration) {
	defer close(w.events)

	timer := time.NewTimer(debounce)
	if !timer.Stop() {
		<-timer.C
	}
	defer timer.Stop()

	pending := false
	for {
		select {
		case <-w.done:
			return
		case _, ok := <-w.raw.Events:
			if !ok {
				return
			}
			pending = true
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(debounce)
		case _, ok := <-w.raw.Errors:
			if !ok {
				return
			}
			// Errors are ignored: the watcher only refreshes opportunistically.
		case <-timer.C:
			if !pending {
				continue
			}
			pending = false
			select {
			case w.events <- struct{}{}:
			default:
			}
		}
	}
}
