package analysis

import (
	"slices"

	"github.com/ritme/backend-go/internal/platform/civildate"
)

// Test-only helpers (no production caller).

// FIGOVariationLimit is FIGO.VariationLimit of version 1.
func FIGOVariationLimit(age int) int { return FIGOOn(civildate.Date{}).VariationLimit(age) }

// IsRange reports whether key is an accepted range.
func IsRange(key string) bool { return slices.Contains(RangeKeys, key) }
