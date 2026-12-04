package lang_test

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/i18n/lang"
	"github.com/ritme/backend-go/internal/platform/jsonx"
	"github.com/ritme/backend-go/internal/platform/validation/phpval"
)

func TestRegistry_PackageGroupsAreListedAndReadable(t *testing.T) {
	fsys := fstest.MapFS{
		"lang/fa/registry_probe.json": {Data: []byte(`{"hello": "سلام :name"}`)},
		"lang/en/registry_probe.json": {Data: []byte(`{"hello": "Hi :name", "only_en": "E"}`)},
	}
	tr := lang.Package(fsys, "lang")

	assert.Contains(t, lang.Groups(), "registry_probe")
	assert.Contains(t, lang.Groups(), "validation", "the shared resources/lang groups are registered too")
	assert.True(t, lang.HasGroup("registry_probe"))
	assert.False(t, lang.HasGroup("nope"))

	assert.Equal(t, "سلام مریم", tr().Trans("registry_probe.hello", map[string]string{"name": "مریم"}, "fa"))
	assert.Equal(t, "E", tr().Trans("registry_probe.only_en", nil, "fa"), "a missing line falls back to English")

	v, ok := lang.Embedded("fa", "registry_probe")
	require.True(t, ok)
	got, _ := phpval.Get(v, "hello")
	assert.Equal(t, "سلام :name", got)
	_, ok = lang.Embedded("ar", "registry_probe")
	assert.False(t, ok)
	_, ok = lang.Embedded("../fa", "registry_probe")
	assert.False(t, ok)

	assert.Panics(t, func() { lang.Package(fstest.MapFS{"lang/fa/registry_probe.json": {Data: []byte(`{}`)}}, "lang") },
		"two packages cannot embed the same group")
}

func TestMerge_OverlaysKeyByKey(t *testing.T) {
	dec := func(s string) any {
		v, err := phpval.Decode([]byte(s))
		require.NoError(t, err)
		return v
	}
	base := dec(`{"a": "A", "n": {"x": "X", "y": "Y"}, "list": ["one", "two"], "num": 3}`)
	got := lang.Merge(base, dec(`{"n": {"y": "Y2"}, "list": {"1": "TWO"}, "a": "", "new": "N"}`))

	enc := func(v any) string {
		b, err := jsonx.Marshal(v, 0)
		require.NoError(t, err)
		return string(b)
	}
	assert.JSONEq(t, `{"a": "A", "n": {"x": "X", "y": "Y2"}, "list": ["one", "TWO"], "num": 3, "new": "N"}`, enc(got))
	assert.JSONEq(t, `{"a": "A", "n": {"x": "X", "y": "Y"}, "list": ["one", "two"], "num": 3}`, enc(base), "base untouched")
	assert.Equal(t, enc(base), enc(lang.Merge(base, nil)))
}
