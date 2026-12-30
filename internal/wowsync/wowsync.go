package wowsync

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"time"

	"github.com/Cakk0708/forever-chatter/internal/config"
)

type Result struct {
	Found      bool
	Button     config.PTTButton
	RawKey     string
	SourcePath string
	ModTime    time.Time
}

var triggerKeyRe = regexp.MustCompile(`\["triggerKey"\]\s*=\s*"([^"]+)"`)

// DefaultSearchRoots returns standard WoW install directories for the current OS.
func DefaultSearchRoots() []string {
	switch runtime.GOOS {
	case "darwin":
		roots := []string{"/Applications/World of Warcraft"}
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			roots = append(roots, filepath.Join(home, "Applications", "World of Warcraft"))
		}
		return roots
	case "windows":
		return []string{
			`C:\Program Files (x86)\World of Warcraft`,
			`C:\Program Files\World of Warcraft`,
			`D:\World of Warcraft`,
			`E:\World of Warcraft`,
			`F:\World of Warcraft`,
			`D:\Games\World of Warcraft`,
			`E:\Games\World of Warcraft`,
		}
	default:
		return nil
	}
}

// FindLatestChatterSavedVars locates the most recently modified Chatter.lua
// across WoW flavor folders (_forever_, _retail_, _classic_, _classic_era_).
func FindLatestChatterSavedVars(customRoot string) (string, time.Time) {
	roots := make([]string, 0, 8)
	if customRoot != "" {
		roots = append(roots, customRoot)
	}
	roots = append(roots, DefaultSearchRoots()...)

	flavors := []string{"_forever_", "_retail_", "_classic_", "_classic_era_"}
	var bestPath string
	var bestTime time.Time

	checkFile := func(p string) {
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			return
		}
		if bestPath == "" || info.ModTime().After(bestTime) {
			bestPath = p
			bestTime = info.ModTime()
		}
	}

	for _, root := range roots {
		// Allow pointing directly at a flavor dir or Chatter.lua itself.
		checkFile(root)
		for _, fl := range flavors {
			pattern := filepath.Join(root, fl, "WTF", "Account", "*", "SavedVariables", "Chatter.lua")
			matches, _ := filepath.Glob(pattern)
			for _, m := range matches {
				checkFile(m)
			}
		}
		// Also check if root itself is a flavor folder like ".../_forever_"
		pattern := filepath.Join(root, "WTF", "Account", "*", "SavedVariables", "Chatter.lua")
		matches, _ := filepath.Glob(pattern)
		for _, m := range matches {
			checkFile(m)
		}
	}
	return bestPath, bestTime
}

// ParseTriggerKey extracts GamepadVoice's triggerKey from Chatter.lua content.
func ParseTriggerKey(content string) (config.PTTButton, string, bool) {
	m := triggerKeyRe.FindStringSubmatch(content)
	if len(m) < 2 {
		return config.ButtonR3, "", false
	}
	raw := m[1]
	switch raw {
	case "PADLSTICK":
		return config.ButtonL3, raw, true
	case "PADBACK":
		return config.ButtonOptions, raw, true
	case "PADRSTICK":
		return config.ButtonR3, raw, true
	case "NONE":
		return config.ButtonNone, raw, true
	default:
		return config.ButtonR3, raw, true
	}
}

// ReadLatest finds and parses the latest Chatter.lua SavedVariables file.
func ReadLatest(customRoot string) Result {
	path, modTime := FindLatestChatterSavedVars(customRoot)
	if path == "" {
		return Result{Button: config.ButtonR3}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Result{Button: config.ButtonR3, SourcePath: path, ModTime: modTime}
	}
	btn, raw, ok := ParseTriggerKey(string(data))
	if !ok {
		// Chatter.lua exists but user hasn't customized triggerKey -> WoW default is PADRSTICK (R3)
		return Result{
			Found:      true,
			Button:     config.ButtonR3,
			RawKey:     "PADRSTICK",
			SourcePath: path,
			ModTime:    modTime,
		}
	}
	return Result{
		Found:      true,
		Button:     btn,
		RawKey:     raw,
		SourcePath: path,
		ModTime:    modTime,
	}
}

// Watch polls Chatter.lua for changes (triggered when WoW flushes SavedVariables on /reload or logout).
func Watch(ctx context.Context, customRoot string, interval time.Duration, onChange func(Result)) {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	last := ReadLatest(customRoot)
	if onChange != nil {
		onChange(last)
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cur := ReadLatest(customRoot)
			if cur.Found != last.Found || cur.Button != last.Button || cur.RawKey != last.RawKey || cur.SourcePath != last.SourcePath || !cur.ModTime.Equal(last.ModTime) {
				last = cur
				if onChange != nil {
					onChange(cur)
				}
			}
		}
	}
}
