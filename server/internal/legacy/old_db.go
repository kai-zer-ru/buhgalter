package legacy

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type OldDBFile struct {
	Path     string `json:"path"`
	Filename string `json:"filename"`
}

func FindOldDB(dataDir, backupDir, dbPath string) []OldDBFile {
	seenPath := map[string]struct{}{}
	seenName := map[string]struct{}{}
	var out []OldDBFile
	add := func(path string) {
		path = filepath.Clean(path)
		if path == "" || path == "." {
			return
		}
		if _, ok := seenPath[path]; ok {
			return
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() || info.Size() < 16 {
			return
		}
		if !looksLikeSQLite(path) {
			return
		}
		name := filepath.Base(path)
		if _, ok := seenName[name]; ok {
			return
		}
		seenPath[path] = struct{}{}
		seenName[name] = struct{}{}
		out = append(out, OldDBFile{Path: path, Filename: name})
	}

	if dbPath != "" {
		add(dbPath)
	}
	if dataDir != "" {
		add(filepath.Join(dataDir, "buhgalter.db"))
		entries, _ := os.ReadDir(dataDir)
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if strings.HasSuffix(strings.ToLower(name), ".db") {
				add(filepath.Join(dataDir, name))
			}
		}
	}
	if backupDir != "" {
		entries, _ := os.ReadDir(backupDir)
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if strings.HasSuffix(strings.ToLower(name), ".db") {
				add(filepath.Join(backupDir, name))
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Filename < out[j].Filename })
	return out
}

func looksLikeSQLite(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var hdr [16]byte
	n, err := f.Read(hdr[:])
	if err != nil || n < 16 {
		return false
	}
	return string(hdr[:15]) == "SQLite format 3"
}

func ResolveOldDB(dataDir, backupDir, dbPath, filename string) (string, bool) {
	filename = filepath.Base(strings.TrimSpace(filename))
	if filename == "" || filename == "." || filename == ".." {
		return "", false
	}
	for _, f := range FindOldDB(dataDir, backupDir, dbPath) {
		if f.Filename == filename {
			return f.Path, true
		}
	}
	return "", false
}
