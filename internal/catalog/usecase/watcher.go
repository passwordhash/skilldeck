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

func StartWatcher(ctx context.Context, roots []string, onChange func()) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("StartWatcher: %w", err)
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("StartWatcher: %w", err)
	}

	rootSet := make(map[string]struct{}, len(roots))
	addedCount := 0
	for _, root := range roots {
		cleanRoot := filepath.Clean(root)
		if filepath.Base(cleanRoot) == "sessions" {
			continue
		}
		info, statErr := os.Stat(cleanRoot)
		if statErr != nil || !info.IsDir() {
			continue
		}
		if addErr := watcher.Add(cleanRoot); addErr == nil {
			addedCount++
			rootSet[cleanRoot] = struct{}{}
			addedCount += addChildDirectories(watcher, cleanRoot)
		}
	}

	if addedCount == 0 {
		_ = watcher.Close()
		return nil
	}

	go runWatcherLoop(ctx, watcher, rootSet, onChange)
	return nil
}

func addChildDirectories(watcher *fsnotify.Watcher, root string) int {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0
	}
	added := 0
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == "sessions" {
			continue
		}
		childPath := filepath.Join(root, entry.Name())
		if addErr := watcher.Add(childPath); addErr == nil {
			added++
		}
	}
	return added
}

func runWatcherLoop(
	ctx context.Context,
	watcher *fsnotify.Watcher,
	rootSet map[string]struct{},
	onChange func(),
) {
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
			if shouldIgnoreWatchEvent(event.Name) {
				continue
			}
			if event.Has(fsnotify.Create) {
				maybeWatchCreatedChildDir(watcher, rootSet, event.Name)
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
		case _, ok := <-watcher.Errors:
			if !ok {
				return
			}
		case <-timerCh:
			timerCh = nil
			debounceTimer = nil
			if onChange != nil {
				onChange()
			}
		}
	}
}

func shouldIgnoreWatchEvent(path string) bool {
	switch filepath.Base(path) {
	case ".skilldeck-origin.json", "settings.json", "config.toml", "skills.json":
		return true
	default:
		return false
	}
}

func maybeWatchCreatedChildDir(watcher *fsnotify.Watcher, rootSet map[string]struct{}, path string) {
	cleanPath := filepath.Clean(path)
	if filepath.Base(cleanPath) == "sessions" {
		return
	}
	if _, isChildOfRoot := rootSet[filepath.Dir(cleanPath)]; !isChildOfRoot {
		return
	}
	info, err := os.Stat(cleanPath)
	if err != nil || !info.IsDir() {
		return
	}
	_ = watcher.Add(cleanPath)
}
