package usecase

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
)

const watcherDebounceDuration = 400 * time.Millisecond

func DefaultWatchRoots(homeDir string) []string {
	return []string{
		filepath.Join(homeDir, ".agents", "skills"),
		filepath.Join(homeDir, ".pi", "agent", "skills"),
		filepath.Join(homeDir, ".pi", "agent", "prompts"),
		filepath.Join(homeDir, ".pi", "agent", "agents"),
		filepath.Join(homeDir, ".codex", "skills"),
		filepath.Join(homeDir, ".codex", "prompts"),
		filepath.Join(homeDir, ".codex", "agents"),
		filepath.Join(homeDir, ".gemini", "config", "skills"),
	}
}

// WatchCallbacks receives watcher events. onChange must return the error of the rescan it
// triggers; onError receives watcher errors and errors returned by onChange.
type WatchCallbacks struct {
	onChange func() error
	onError  func(error)
}

// StartWatcher watches roots and their direct subdirectories, following symlinked skill
// directories. A root that is missing or removed later is re-added when it appears again.
// onChange is debounced. The watcher stops with ctx.
func StartWatcher(ctx context.Context, roots []string, onChange func() error, onError func(error)) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("StartWatcher: %w", err)
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("StartWatcher: %w", err)
	}
	state := &watcherState{
		watcher:      watcher,
		roots:        make([]string, 0, len(roots)),
		rootSet:      make(map[string]struct{}, len(roots)),
		added:        make(map[string]struct{}, len(roots)),
		symlinkRoots: make(map[string]string),
		callbacks: WatchCallbacks{
			onChange: onChange,
			onError:  onError,
		},
	}
	addedCount := 0
	for _, root := range roots {
		cleanRoot := filepath.Clean(root)
		if filepath.Base(cleanRoot) == "sessions" {
			continue
		}
		if _, exists := state.rootSet[cleanRoot]; exists {
			continue
		}
		state.rootSet[cleanRoot] = struct{}{}
		state.roots = append(state.roots, cleanRoot)
		if info, statErr := os.Stat(cleanRoot); statErr == nil && info.IsDir() {
			addedCount += state.watchRoot(cleanRoot)
		} else {
			// Watch the parent so the root is picked up when it is created.
			_ = watcher.Add(filepath.Dir(cleanRoot))
		}
	}

	if addedCount == 0 && len(state.roots) == 0 {
		_ = watcher.Close()
		return nil
	}

	go state.run(ctx)
	return nil
}

type watcherState struct {
	watcher *fsnotify.Watcher
	roots   []string
	rootSet map[string]struct{}
	added   map[string]struct{}
	// symlinkRoots maps a symlinked skill directory's resolved target to the logical watch
	// root it belongs to. macOS kqueue delivers no file events for a symlinked child when
	// its parent directory is watched too, so the resolved target is watched instead and
	// events arriving under the target spelling are mapped back here.
	symlinkRoots map[string]string
	callbacks    WatchCallbacks
}

// watchRoot adds root and its direct subdirectories. It returns the number of added watches.
func (state *watcherState) watchRoot(root string) int {
	if _, exists := state.added[root]; exists {
		return 0
	}
	if err := state.watcher.Add(root); err != nil {
		return 0
	}
	state.added[root] = struct{}{}
	return 1 + state.watchChildren(root)
}

// watchChildren adds the direct subdirectories of root. A symlinked child is watched
// through its resolved target: macOS kqueue delivers no file events for a symlinked child
// when its parent directory is watched too, and rootOf maps the target-spelled event paths
// back to root. Changing content of an existing file inside the target is the case that
// must keep working (dotfiles-style skills edited in their git checkout).
func (state *watcherState) watchChildren(root string) int {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0
	}
	added := 0
	for _, entry := range entries {
		if entry.Name() == "sessions" {
			continue
		}
		childPath := filepath.Join(root, entry.Name())
		info, statErr := os.Stat(childPath)
		if statErr != nil || !info.IsDir() {
			continue
		}
		watchPath := childPath
		if entry.Type()&os.ModeSymlink != 0 {
			resolved, resolveErr := filepath.EvalSymlinks(childPath)
			if resolveErr != nil {
				continue
			}
			watchPath = resolved
			state.symlinkRoots[filepath.Clean(resolved)] = root
		}
		if _, exists := state.added[watchPath]; exists {
			continue
		}
		if addErr := state.watcher.Add(watchPath); addErr == nil {
			state.added[watchPath] = struct{}{}
			added++
		}
	}
	return added
}

func (state *watcherState) isRoot(path string) bool {
	_, exists := state.rootSet[path]
	return exists
}

// rootOf returns the root that path belongs to: the root itself, a root above it, or a
// root containing the symlink whose resolved target the path lives under.
func (state *watcherState) rootOf(path string) string {
	cleanPath := filepath.Clean(path)
	if state.isRoot(cleanPath) {
		return cleanPath
	}
	for _, root := range state.roots {
		if len(cleanPath) > len(root) && cleanPath[:len(root)] == root && cleanPath[len(root)] == filepath.Separator {
			return root
		}
	}
	for target, root := range state.symlinkRoots {
		if len(cleanPath) > len(target) && cleanPath[:len(target)] == target && cleanPath[len(target)] == filepath.Separator {
			return root
		}
	}
	return ""
}

func (state *watcherState) reportError(err error) {
	if err == nil || state.callbacks.onError == nil {
		return
	}
	state.callbacks.onError(err)
}

func (state *watcherState) run(ctx context.Context) {
	watcher := state.watcher
	defer func() {
		_ = watcher.Close()
	}()

	var debounceTimer *time.Timer
	var timerCh <-chan time.Time

	for {
		select {
		case <-ctx.Done():
			if debounceTimer != nil {
				debounceTimer.Stop()
			}
			return
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}
			if !state.handleEvent(event) {
				continue
			}
			if debounceTimer == nil {
				debounceTimer = time.NewTimer(watcherDebounceDuration)
				timerCh = debounceTimer.C
				continue
			}
			if !debounceTimer.Stop() {
				select {
				case <-debounceTimer.C:
				default:
				}
			}
			debounceTimer.Reset(watcherDebounceDuration)
		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			state.reportError(fmt.Errorf("filesystem watcher: %w", err))
		case <-timerCh:
			timerCh = nil
			debounceTimer = nil
			if state.callbacks.onChange != nil {
				if err := state.callbacks.onChange(); err != nil {
					state.reportError(fmt.Errorf("watcher rescan: %w", err))
				}
			}
		}
	}
}

// handleEvent updates watches after an event and reports whether the event is relevant and
// must trigger a rescan.
func (state *watcherState) handleEvent(event fsnotify.Event) bool {
	cleanPath := filepath.Clean(event.Name)
	if filepath.Base(cleanPath) == "sessions" {
		return false
	}
	root := state.rootOf(cleanPath)

	if event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename) {
		if _, wasAdded := state.added[cleanPath]; wasAdded && !pathIsDir(cleanPath) {
			delete(state.added, cleanPath)
		}
		if state.isRoot(cleanPath) && !pathIsDir(cleanPath) {
			delete(state.added, cleanPath)
			// Watch the parent to see the root being recreated.
			_ = state.watcher.Add(filepath.Dir(cleanPath))
		}
	}

	if event.Has(fsnotify.Create) || event.Has(fsnotify.Rename) {
		if state.isRoot(cleanPath) && pathIsDir(cleanPath) {
			state.watchRoot(cleanPath)
			return true
		}
		if root != "" {
			if pathIsDir(cleanPath) {
				state.watchRoot(cleanPath)
			}
			return true
		}
	}

	if root != "" {
		return !shouldIgnoreWatchEvent(cleanPath)
	}
	return false
}

func shouldIgnoreWatchEvent(path string) bool {
	switch filepath.Base(path) {
	case ".skilldeck-origin.json", "settings.json", "config.toml", "skills.json":
		return true
	default:
		return false
	}
}

func pathIsDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
