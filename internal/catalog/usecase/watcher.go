package usecase

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/fsnotify/fsnotify"
)

const watcherDebounceDuration = 400 * time.Millisecond

func StartWatcher(ctx context.Context, roots []string, onChange func()) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("StartWatcher: %w", err)
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("StartWatcher: %w", err)
	}

	addedCount := 0
	for _, root := range roots {
		info, statErr := os.Stat(root)
		if statErr != nil || !info.IsDir() {
			continue
		}
		if addErr := watcher.Add(root); addErr == nil {
			addedCount++
		}
	}

	if addedCount == 0 {
		_ = watcher.Close()
		return nil
	}

	go runWatcherLoop(ctx, watcher, onChange)
	return nil
}

func runWatcherLoop(ctx context.Context, watcher *fsnotify.Watcher, onChange func()) {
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
		case _, ok := <-watcher.Events:
			if !ok {
				return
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
