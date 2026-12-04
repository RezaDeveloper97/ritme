package lang

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ritme/backend-go/internal/platform/validation/phpval"
)

// checkInterval bounds how often a locale's storage directory is stat'ed: a request can
// ask for dozens of lines, and an admin edit showing up a second later is fine.
var checkInterval = time.Second

// localePattern keeps request locales from escaping the lang directory (codes are
// normalised lower-case by the admin API; the loader is lenient about case and "_").
var localePattern = regexp.MustCompile(`^[A-Za-z]{2,3}([-_][A-Za-z0-9]{2,8})?$`)

// WithStorage returns a copy of t that overlays storagePath/app/lang/<locale>/<group>.json
// on the embedded groups key by key (a stored key wins; a key the stored file lacks keeps the
// embedded line of the same locale, so a later deploy's new keys still show). Only the groups
// t embeds (in any locale) are read. "" returns t unchanged.
func (t *Translator) WithStorage(storagePath string) *Translator {
	if storagePath == "" {
		return t
	}
	known := map[string]bool{}
	for _, groups := range t.lines {
		for g := range groups {
			known[g] = true
		}
	}
	c := *t
	c.storage = &storageOverlay{dir: filepath.Join(storagePath, "app", "lang"), known: known, locales: map[string]*localeFiles{}}
	return &c
}

// storageOverlay caches the decoded storage groups per locale, reloading a locale when
// the set, size or mtime of its *.json files changes (the admin writes temp + rename).
type storageOverlay struct {
	dir     string
	known   map[string]bool // the translator's own groups; other files in the directory are not read
	mu      sync.Mutex
	locales map[string]*localeFiles
}

type localeFiles struct {
	checked time.Time
	sig     string
	groups  map[string]any
	merged  map[string]any // group → stored file merged over the embedded one (built on first use)
}

// group is the stored <locale>/<group> merged over embedded (ok=false: nothing stored).
func (s *storageOverlay) group(locale, group string, embedded any) (any, bool) {
	lf := s.files(locale)
	if lf == nil {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := lf.merged[group]; ok {
		return v, true
	}
	stored, ok := lf.groups[group]
	if !ok {
		return nil, false
	}
	v := stored
	if embedded != nil {
		v = Merge(embedded, stored)
	}
	lf.merged[group] = v
	return v, true
}

func (s *storageOverlay) files(locale string) *localeFiles {
	if !localePattern.MatchString(locale) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	lf := s.locales[locale]
	now := time.Now()
	if lf != nil && now.Sub(lf.checked) < checkInterval {
		return lf
	}
	dir := filepath.Join(s.dir, locale)
	sig, files := scan(dir, s.known)
	if lf != nil && lf.sig == sig {
		lf.checked = now
		return lf
	}
	lf = &localeFiles{checked: now, sig: sig, groups: load(dir, files), merged: map[string]any{}}
	s.locales[locale] = lf
	return lf
}

// scan lists dir's files of the known groups with a signature of their names, sizes and mtimes.
func scan(dir string, known map[string]bool) (string, []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", nil // no directory = no overlay
	}
	var b strings.Builder
	files := make([]string, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || filepath.Ext(name) != ".json" || !known[strings.TrimSuffix(name, ".json")] {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, name)
		fmt.Fprintf(&b, "%s|%d|%d\n", name, info.Size(), info.ModTime().UnixNano())
	}
	return b.String(), files
}

// load decodes the group files; an unreadable or malformed file is skipped (the embedded
// group, if any, stays in effect) and logged once per change.
func load(dir string, files []string) map[string]any {
	groups := make(map[string]any, len(files))
	for _, name := range files {
		p := filepath.Join(dir, name)
		data, err := os.ReadFile(p) //nolint:gosec // G304: locale matched localePattern, name from ReadDir
		if err == nil {
			var v any
			if v, err = phpval.Decode(data); err == nil {
				groups[strings.TrimSuffix(name, ".json")] = v
				continue
			}
		}
		slog.Warn("lang: ignoring storage lang file", "file", p, "err", err)
	}
	return groups
}
