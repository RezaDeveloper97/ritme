package registry_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/internal/admin/messages/registry"
	"github.com/ritme/backend-go/internal/messages/conditionnudges"
	"github.com/ritme/backend-go/internal/messages/content"
	"github.com/ritme/backend-go/internal/messages/menomessages"
	"github.com/ritme/backend-go/internal/platform/validation/phpval"
)

func TestGroups(t *testing.T) {
	names := registry.GroupNames()
	assert.Equal(t, []string{registry.WeekTipGroup, registry.AlertGroup, registry.SetupGroup}, names[:3])
	for _, g := range content.Groups() {
		if slices.Contains(registry.Retired, g) {
			continue
		}
		assert.Contains(t, names, g, "every code-fallback group that still shows is registered")
		assert.Equal(t, content.Items(g), registry.Keys(g))
	}

	keys := registry.Keys(registry.WeekTipGroup)
	require.Len(t, keys, registry.MaxWeek)
	assert.Equal(t, "1", keys[0])
	assert.Equal(t, strconv.Itoa(registry.MaxWeek), keys[len(keys)-1])

	alert := registry.Keys(registry.AlertGroup)
	assert.Equal(t, []string{"legend"}, alert, "the alert rules are preg.* message rules (goose 00136)")
	assert.Equal(t, []string{"welcome", "dating", "source_lmp", "source_ultrasound", "source_manual", "history",
		"result", "due_disclaimer", "calendar_note", "loss_exit"}, registry.Keys(registry.SetupGroup))

	it, ok := registry.Lookup(registry.AlertGroup, registry.LegendKey)
	require.True(t, ok)
	assert.True(t, it.Typed)
	_, ok = registry.Lookup(registry.AlertGroup, "nope")
	assert.False(t, ok)
	_, ok = registry.Lookup("free_text_group", "x")
	assert.False(t, ok)
}

// D-216: the groups whose messages moved into the engine are no longer registered (nothing to list, create or edit).
func TestRetiredGroupsAreNotRegistered(t *testing.T) {
	names := registry.GroupNames()
	for _, g := range registry.Retired {
		assert.NotContains(t, names, g)
		assert.Nil(t, registry.Keys(g), g)
	}
	assert.Contains(t, registry.Retired, conditionnudges.Group)
	assert.Contains(t, registry.Retired, menomessages.Group)
	assert.NotContains(t, names, "correlation_common", "the pregnancy smart tip is tip.preg.* rules (goose 00135)")
}

func TestDerivedSchema(t *testing.T) {
	it, ok := registry.Lookup("bmi_message", "normal")
	require.True(t, ok)
	assert.False(t, it.Typed)
	kinds := map[string]registry.Kind{}
	for _, f := range it.Fields {
		kinds[f.Key] = f.Kind
	}
	assert.Equal(t, map[string]registry.Kind{"message": registry.KindText}, kinds)
}

func TestBuild(t *testing.T) {
	it, _ := registry.Lookup(registry.AlertGroup, registry.LegendKey)
	in, err := phpval.Decode([]byte(`{"extra":1,"title":"T","levels":{"info":{"label":"I","x":1}},"window_note":"W",
		"disclaimer":"D"}`))
	require.NoError(t, err)
	b, err := json.Marshal(registry.Build(it.Fields, in))
	require.NoError(t, err)
	assert.Equal(t, `{"window_note":"W","title":"T","levels":{"info":{"label":"I","description":null},`+
		`"suggestion":{"label":null,"description":null},"follow_up":{"label":null,"description":null},`+
		`"urgent":{"label":null,"description":null}},"disclaimer":"D"}`, string(b),
		"schema order, nested objects filled, unknown keys dropped")
}

func TestIsLink(t *testing.T) {
	for s, want := range map[string]bool{
		"https://ritme.app/a": true, "http://x.y": true, "/pregnancy/weeks/8": true,
		"//evil.com": false, "javascript:alert(1)": false, "ftp://x.y": false, "no": false, "/a b": false,
	} {
		assert.Equal(t, want, registry.IsLink(s), s)
	}
}
