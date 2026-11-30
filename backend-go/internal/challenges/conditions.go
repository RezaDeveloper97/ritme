// Package challenges is «پیشنهاد امروز» (today's suggestion, D-219, user decision 2026-11-29): one small thing to do
// today, fitted to her situation. The admin authors suggestions (the `challenges` table) with optional conditions on
// the user's mode, cycle phase / PMS window and today's logged symptoms; one picker (Pick) chooses the day's
// suggestion for the home section, GET /home/sections/challenge and the message feed's daily_challenge slot, so web,
// Android and the feed agree. Whether she did it lives only on her device: nothing about doing it is stored.
package challenges

import (
	"bytes"
	"encoding/json"
	"slices"

	"github.com/ritme/backend-go/db"
	"github.com/ritme/backend-go/internal/messages/facts"
	"github.com/ritme/backend-go/internal/messages/rules"
)

// PhasePMS is the phase condition «PMS / period close»: the fact is_pms_window is true.
const PhasePMS = "pms"

// Modes are the life-mode codes a suggestion may target.
var Modes = []string{"cycle", "ttc", "pregnancy", "postpartum", "menopause", "teen"}

// Phases are the phase codes a suggestion may target: the engine's main phases (but unknown) and pms.
var Phases = []string{"menstrual", "follicular", "fertile", "luteal", "period_expected", PhasePMS}

// cycleModes are the modes with a cycle: only they can match a phase condition.
var cycleModes = []string{"cycle", "ttc", "teen"}

// Symptoms are the symptom codes a suggestion may target (the symptoms_today codes).
func Symptoms() []string { return facts.DayCodeList() }

// Fact names the picker reads (the message fact registry, internal/messages/facts).
const (
	FactMode      = "mode"
	FactLifeMode  = "life_mode"
	FactMainPhase = "main_phase"
	FactPMS       = "is_pms_window"
	FactSymptoms  = facts.SymptomsToday
)

// Conditions are a suggestion's conditions (challenges.conditions). Every list may be empty = any; AND across the
// non-empty lists, OR inside a list.
type Conditions struct {
	Modes    []string `json:"modes"`
	Phases   []string `json:"phases"`
	Symptoms []string `json:"symptoms"`
	// Broken marks a stored value that does not parse: such a suggestion never matches.
	Broken bool `json:"-"`
}

// ParseConditions reads the column (NULL, JSON null and {} are no conditions).
func ParseConditions(raw db.NullRawJSON) Conditions {
	if !raw.Valid {
		return Conditions{}
	}
	b := bytes.TrimSpace(raw.V)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return Conditions{}
	}
	var c Conditions
	if err := json.Unmarshal(b, &c); err != nil {
		return Conditions{Broken: true}
	}
	return c
}

// Specificity is the number of non-empty condition lists (0…3): a more specific match beats a general one.
func (c Conditions) Specificity() int {
	n := 0
	for _, l := range [][]string{c.Modes, c.Phases, c.Symptoms} {
		if len(l) > 0 {
			n++
		}
	}
	return n
}

// Normalized is c with nil lists as empty ones and duplicates dropped (the stored and echoed JSON).
func (c Conditions) Normalized() Conditions {
	return Conditions{Modes: uniq(c.Modes), Phases: uniq(c.Phases), Symptoms: uniq(c.Symptoms)}
}

func uniq(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// User is what the conditions look at: her mode, today's main phase, the PMS window and today's symptom codes.
type User struct {
	Mode     string
	Phase    string // "" or "unknown" = no main phase
	PMS      bool
	Symptoms []string
}

// UserOf reads the user from message facts: mode (the engine mode, else the life mode), main_phase, is_pms_window and
// symptoms_today. An absent fact is the zero value.
func UserOf(f rules.Facts) User {
	var u User
	if m, ok := f[FactMode].(string); ok && m != "" {
		u.Mode = m
	} else if m, ok := f[FactLifeMode].(string); ok {
		u.Mode = m
	}
	u.Phase, _ = f[FactMainPhase].(string)
	u.PMS, _ = f[FactPMS].(bool)
	switch l := f[FactSymptoms].(type) {
	case []string:
		u.Symptoms = l
	case []any:
		for _, v := range l {
			if s, ok := v.(string); ok {
				u.Symptoms = append(u.Symptoms, s)
			}
		}
	}
	return u
}

// Matches reports whether the conditions hold for the user. A phase condition needs a mode with a cycle (cycle, ttc,
// teen) and a known main phase (never unknown): her main phase in the list, or pms in the list while the PMS window is
// on.
func (c Conditions) Matches(u User) bool {
	if c.Broken {
		return false
	}
	if len(c.Modes) > 0 && !slices.Contains(c.Modes, u.Mode) {
		return false
	}
	if len(c.Phases) > 0 {
		if !slices.Contains(cycleModes, u.Mode) || u.Phase == "" || u.Phase == "unknown" {
			return false
		}
		inPhase := u.Phase != PhasePMS && slices.Contains(c.Phases, u.Phase)
		inPMS := u.PMS && slices.Contains(c.Phases, PhasePMS)
		if !inPhase && !inPMS {
			return false
		}
	}
	if len(c.Symptoms) > 0 && !slices.ContainsFunc(c.Symptoms, func(s string) bool { return slices.Contains(u.Symptoms, s) }) {
		return false
	}
	return true
}

// Need are the fact names the conditions of a pool read (none for a pool of general suggestions).
func Need(pool []Suggestion) []string {
	var modes, phases, symptoms bool
	for _, s := range pool {
		c := s.Conditions
		modes = modes || len(c.Modes) > 0
		phases = phases || len(c.Phases) > 0
		symptoms = symptoms || len(c.Symptoms) > 0
	}
	var out []string
	if modes || phases {
		out = append(out, FactMode, FactLifeMode)
	}
	if phases {
		out = append(out, FactMainPhase, FactPMS)
	}
	if symptoms {
		out = append(out, FactSymptoms)
	}
	return out
}
