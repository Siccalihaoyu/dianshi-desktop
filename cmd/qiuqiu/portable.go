package main

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"github.com/arixbit/qiuqiu-desktop/internal/fileurl"
)

// usePortableDataDir turns the app portable: when a "data" folder sits next to
// the executable, sources, preferences, caches and logs all live inside it
// instead of %APPDATA%. That makes the whole folder copy-and-send — a friend who
// unzips it and double-clicks sees the same sources and the same skin without
// importing anything.
func usePortableDataDir() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	dir := filepath.Join(filepath.Dir(exe), "data")
	fi, statErr := os.Stat(dir)
	if statErr != nil || !fi.IsDir() {
		// A bare "portable" marker gets a fresh data folder beside the exe.
		if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "portable")); err != nil {
			return false
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	cache := filepath.Join(dir, "cache")
	_ = os.MkdirAll(cache, 0o755)
	mygo.App.SetPath(mygo.PathUserData, dir)
	mygo.App.SetPath(mygo.PathCache, cache)
	mygo.App.SetPath(mygo.PathLogs, filepath.Join(dir, "logs"))
	return true
}

// bundledSourceDir is where a portable bundle keeps its own source files.
func bundledSourceDir() string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "sources")
}

// bundledSourceURL keeps a shipped source usable after the folder is moved or
// unpacked on another machine. "source://name" reads <data>/sources/name, and a
// file: URL whose target is missing (it was written on the sender's disk) falls
// back to the file of the same name inside <data>/sources.
func bundledSourceURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return raw
	}
	dir := bundledSourceDir()
	if name, ok := strings.CutPrefix(s, "source://"); ok {
		if p := filepath.Join(dir, filepath.FromSlash(name)); fileExists(p) {
			return fileURLOf(p)
		}
		return raw
	}
	if strings.HasPrefix(s, "file://") {
		p, err := fileurl.Path(s)
		if err != nil || fileExists(p) {
			return raw
		}
		if cand := filepath.Join(dir, filepath.Base(p)); fileExists(cand) {
			return fileURLOf(cand)
		}
	}
	return raw
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

func fileURLOf(p string) string {
	return (&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(p)}).String()
}
