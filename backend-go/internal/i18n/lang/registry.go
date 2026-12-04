package lang

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/ritme/backend-go/internal/platform/validation/phpval"
	langfs "github.com/ritme/backend-go/resources/lang"
)

// The server-text registry: every group a translator of this binary reads — the shared resources/lang groups and the
// lang/<code>/<group>.json files each domain package embeds — so the admin can list and edit them
// (Admin → Languages → Translations → server texts). An edit is written to STORAGE_PATH/app/lang/<code>/<group>.json
// and overlaid on the embedded file key by key (storage.go): no deploy, no restart.
var registry = struct {
	sync.RWMutex
	groups map[string]fs.FS // group → the embedded <code>/<group>.json tree it lives in
}{groups: map[string]fs.FS{}}

func init() { register(langfs.FS) }

// register adds fsys's groups. Group names are global (one storage directory per language), so two packages
// embedding the same group name is a programming error caught at start-up.
func register(fsys fs.FS) {
	files, err := fs.Glob(fsys, "*/*.json")
	if err != nil {
		panic(fmt.Errorf("lang: register: %w", err))
	}
	registry.Lock()
	defer registry.Unlock()
	for _, f := range files {
		group := strings.TrimSuffix(path.Base(f), ".json")
		if prev, ok := registry.groups[group]; ok && prev != fsys {
			panic(fmt.Errorf("lang: group %q is embedded by two packages", group))
		}
		registry.groups[group] = fsys
	}
}

// Package registers the lang/<code>/<group>.json files a domain package embeds (dir is the folder inside fsys,
// usually "lang") and returns its translator, built on first use with the storage overlay of STORAGE_PATH.
//
//	//go:embed lang/*/*.json
//	var langFS embed.FS
//	var translator = lang.Package(langFS, "lang")
func Package(fsys fs.FS, dir string) func() *Translator {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(fmt.Errorf("lang: package: %w", err))
	}
	register(sub)
	return sync.OnceValue(func() *Translator {
		t, err := New(sub, FallbackLocale)
		if err != nil {
			panic(err) // embedded files are checked by the package tests
		}
		return t.WithStorage(os.Getenv("STORAGE_PATH"))
	})
}

// Groups lists every registered group, sorted.
func Groups() []string {
	registry.RLock()
	defer registry.RUnlock()
	out := make([]string, 0, len(registry.groups))
	for g := range registry.groups {
		out = append(out, g)
	}
	sort.Strings(out)
	return out
}

// HasGroup reports whether group is registered.
func HasGroup(group string) bool {
	registry.RLock()
	defer registry.RUnlock()
	_, ok := registry.groups[group]
	return ok
}

// Embedded is the decoded embedded <locale>/<group>.json (no storage, no fallback); ok=false when the package ships
// no file for that locale.
func Embedded(locale, group string) (any, bool) {
	registry.RLock()
	fsys, ok := registry.groups[group]
	registry.RUnlock()
	if !ok || !localePattern.MatchString(locale) {
		return nil, false
	}
	b, err := fs.ReadFile(fsys, locale+"/"+group+".json")
	if err != nil {
		return nil, false
	}
	v, err := phpval.Decode(b)
	if err != nil {
		return nil, false
	}
	return v, true
}

// Merge overlays override on base key by key (nested arrays merge, a null or "" leaf of override keeps base's), the
// way an admin edit is laid over the embedded file. Neither argument is modified.
func Merge(base, override any) any {
	if !phpval.IsArray(override) {
		if override == nil || override == "" {
			return base
		}
		return override
	}
	if !phpval.IsArray(base) {
		base = phpval.NewMap()
	}
	out := phpval.NewMap()
	keys, vals := phpval.Entries(base)
	for i, k := range keys {
		out.Set(k, phpval.Clone(vals[i]))
	}
	keys, vals = phpval.Entries(override)
	for i, k := range keys {
		cur, _ := out.Get(k)
		if phpval.IsArray(vals[i]) && phpval.IsArray(cur) {
			out.Set(k, Merge(cur, vals[i]))
			continue
		}
		if vals[i] == nil || vals[i] == "" {
			continue
		}
		out.Set(k, phpval.Clone(vals[i]))
	}
	return phpval.Packed(out)
}
