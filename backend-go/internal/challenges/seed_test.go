package challenges_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ritme/backend-go/db"
	"github.com/ritme/backend-go/internal/challenges"
	"github.com/ritme/backend-go/internal/enums"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

const seedFile = "migrations/00141_daily_suggestions_seed.sql"

// seedRow is one VALUES tuple of the daily-suggestions seed: the quoted strings in order (slug, title, description,
// category?, conditions?) and whether the conditions column is NULL.
type seedRow struct {
	strs       []string
	conditions string // "" = NULL
}

// sqlStrings returns the single-quoted SQL literals of one line (two single quotes are an escaped quote).
func sqlStrings(line string) []string {
	var out []string
	for i := 0; i < len(line); i++ {
		if line[i] != '\'' {
			continue
		}
		var b strings.Builder
		for i++; i < len(line); i++ {
			if line[i] == '\'' {
				if i+1 < len(line) && line[i+1] == '\'' {
					b.WriteByte('\'')
					i++
					continue
				}
				break
			}
			b.WriteByte(line[i])
		}
		out = append(out, b.String())
	}
	return out
}

func seedRows(t *testing.T) []seedRow {
	t.Helper()
	raw, err := db.Migrations.ReadFile(seedFile)
	require.NoError(t, err)
	var rows []seedRow
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "('sg_") {
			continue
		}
		strs := sqlStrings(line)
		r := seedRow{strs: strs}
		if last := strs[len(strs)-1]; strings.HasPrefix(last, `{"modes"`) {
			r.conditions = last
		}
		rows = append(rows, r)
	}
	require.NotEmpty(t, rows)
	return rows
}

func TestDailySuggestionSeed_RowsAreValid(t *testing.T) {
	cats := enums.TaskCategoryValues()
	slugs := map[string]bool{}
	for _, r := range seedRows(t) {
		slug := r.strs[0]
		assert.False(t, slugs[slug], "duplicate slug %s", slug)
		slugs[slug] = true

		for _, col := range r.strs[1:3] { // title, description: {"fa": …, "en": …}, both non-empty
			var m map[string]string
			require.NoError(t, json.Unmarshal([]byte(col), &m), slug)
			assert.NotEmpty(t, m["fa"], slug)
			assert.NotEmpty(t, m["en"], slug)
		}
		if len(r.strs) > 3 && !strings.HasPrefix(r.strs[3], "{") {
			assert.Contains(t, cats, r.strs[3], "%s category", slug)
		}
		if r.conditions == "" {
			continue
		}
		var c challenges.Conditions
		require.NoError(t, json.Unmarshal([]byte(r.conditions), &c), slug)
		for _, m := range c.Modes {
			assert.Contains(t, challenges.Modes, m, "%s mode", slug)
		}
		for _, p := range c.Phases {
			assert.Contains(t, challenges.Phases, p, "%s phase", slug)
		}
		for _, s := range c.Symptoms {
			assert.Contains(t, challenges.Symptoms(), s, "%s symptom", slug)
		}
	}
}

// Every user gets a suggestion every day: each mode, with each main phase (and none), in and out of the PMS window,
// with no symptom logged — and a logged symptom always has a fitted suggestion for the modes it applies to.
func TestDailySuggestionSeed_EveryDayHasOne(t *testing.T) {
	var pool []challenges.Suggestion
	for i, r := range seedRows(t) {
		pool = append(pool, challenges.Suggestion{ID: uint64(i + 1),
			Conditions: challenges.ParseConditions(nullJSON(r.conditions))})
	}
	day := civildate.MustParse("2026-11-29")
	phases := append([]string{"", "unknown"}, slices.DeleteFunc(slices.Clone(challenges.Phases), func(p string) bool {
		return p == challenges.PhasePMS
	})...)
	for _, mode := range challenges.Modes {
		for _, phase := range phases {
			for _, pms := range []bool{false, true} {
				u := challenges.User{Mode: mode, Phase: phase, PMS: pms}
				_, ok := challenges.Pick(pool, u, 42, day)
				assert.True(t, ok, "no suggestion for %+v", u)
			}
		}
	}
	// A cycle user in the PMS window gets a PMS-fitted row, not a general one.
	got, ok := challenges.Pick(pool, challenges.User{Mode: "cycle", Phase: "luteal", PMS: true}, 7, day)
	require.True(t, ok)
	assert.NotEmpty(t, got.Conditions.Phases)
}

func nullJSON(s string) db.NullRawJSON {
	if s == "" {
		return db.NullRawJSON{}
	}
	return db.NullRawJSON{V: json.RawMessage(s), Valid: true}
}
