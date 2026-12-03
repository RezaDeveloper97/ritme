package feed

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ritme/backend-go/internal/messages/compiled"
	"github.com/ritme/backend-go/internal/messages/rules"
	"github.com/ritme/backend-go/internal/messages/store"
)

// BE02-10: a variable only a translation reads is prefetched for the slot (else that language never renders it).
func TestExtras_TranslationVariables(t *testing.T) {
	r := rules.Rule{ID: 77, Kind: rules.KindClinical, Level: rules.LevelInfo, Placement: "smart_tip",
		Status: rules.StatusApproved, IsActive: true, Version: 1, ApprovedVersion: 1, AudiencePercent: 100,
		HoursFrom: -1, HoursTo: -1, Content: rules.Content{A: rules.Variant{Title: "سلام", Body: "روز {cycle_day}"}}}
	comp := compiled.CompileRules([]rules.Rule{r})
	comp.Rows = []store.MessageRule{{ID: 77,
		Content: `{"a":{"title":"سلام","body":"روز {cycle_day}"},"translations":{"en":{"a":{"title":"Hi {name}","body":"Day {cycle_day}"}}}}`}}
	x := extrasOf(context.Background(), &fakeQ{}, comp)
	vars := x.placeholders([]string{"smart_tip"})
	assert.Contains(t, vars, "name")
	assert.Contains(t, vars, "cycle_day")
	assert.Len(t, vars, 2, "deduplicated")
	assert.Empty(t, x.placeholders([]string{"daily_advice"}), "another slot reads none")
}
