// Package watcher wraps fsnotify so callers get a single debounced
// "changed" callback when a target file is written. Two subtleties it
// hides:
//
//   - Editors like vim atomic-save by writing a temp file next door and
//     renaming it over the target. The rename fires RENAME/CREATE on the
//     directory, not on the file we asked about. So we watch the parent
//     directory and filter by basename.
//   - Applications often issue two or three write syscalls in quick
//     succession (open/write/close, or truncate/write). A short debounce
//     collapses them into one callback so the frontend re-renders once.
package watcher

import (
	"errors"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// DefaultDebounce is the interval a Watcher waits after the last event
// before firing the callback. 150ms is short enough to feel instant and
// long enough to swallow open/write/close bursts.
const DefaultDebounce = 150 * time.Millisecond

// Watcher runs in its own goroutine until Close is called.
type Watcher struct {
	fs       *fsnotify.Watcher
	target   string // absolute path we're notifying about
	dir      string // parent dir being watched
	base     string // filepath.Base(target)
	onChange func()
	debounce time.Duration

	mu      sync.Mutex
	timer   *time.Timer // pending debounced fire
	closed  bool
	closeCh chan struct{}
}

// Start begins watching path. onChange runs in the watcher's goroutine
// after the debounce window closes; it must not block for long. Passing
// an empty path is a caller bug and returns an error.
func Start(path string, onChange func()) (*Watcher, error) {
	if path == "" {
		return nil, errors.New("watcher: empty path")
	}
	if onChange == nil {
		return nil, errors.New("watcher: nil onChange")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(abs)
	if err := fw.Add(dir); err != nil {
		fw.Close()
		return nil, err
	}
	w := &Watcher{
		fs:       fw,
		target:   abs,
		dir:      dir,
		base:     filepath.Base(abs),
		onChange: onChange,
		debounce: DefaultDebounce,
		closeCh:  make(chan struct{}),
	}
	go w.loop()
	return w, nil
}

// Close stops the goroutine and releases the fsnotify handle. Safe to
// call multiple times.
func (w *Watcher) Close() error {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil
	}
	w.closed = true
	if w.timer != nil {
		w.timer.Stop()
	}
	w.mu.Unlock()
	close(w.closeCh)
	return w.fs.Close()
}

func (w *Watcher) loop() {
	for {
		select {
		case <-w.closeCh:
			return
		case ev, ok := <-w.fs.Events:
			if !ok {
				return
			}
			if !w.matches(ev) {
				continue
			}
			w.schedule()
		case _, ok := <-w.fs.Errors:
			if !ok {
				return
			}
			// Errors from fsnotify (queue overflow, backend hiccups) are
			// non-fatal for our purposes; keep going.
		}
	}
}

// matches decides whether an event on the parent dir concerns our file.
// We look at basename because rename-swap sends events under the temp
// name too, but the visible effect the user cares about is that the file
// with our target name now has new content.
func (w *Watcher) matches(ev fsnotify.Event) bool {
	if filepath.Base(ev.Name) != w.base {
		return false
	}
	// Any of these means content may have changed under our filename.
	return ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename|fsnotify.Remove) != 0
}

// schedule (re)arms the debounce timer. Calling it repeatedly within the
// debounce window collapses the bursts into a single callback.
func (w *Watcher) schedule() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	if w.timer == nil {
		w.timer = time.AfterFunc(w.debounce, w.fire)
	} else {
		w.timer.Reset(w.debounce)
	}
}

func (w *Watcher) fire() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.mu.Unlock()
	w.onChange()
}
