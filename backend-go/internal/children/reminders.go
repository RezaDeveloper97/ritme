package children

import (
	"sort"

	"github.com/ritme/backend-go/internal/platform/jsonx"
)

// Vaccine reminders («یادآور واکسن و پایش رشد · ۳ روز قبل از هر مراجعه»): GET /children/reminders is the in-app due
// list (DueReminders). There is no push sender for them yet; the unused push planner was removed in the 2026-12 audit
// (BE05-16) — a sender would go through notifications.Decide / notifications.Render under the checkups category with
// a localized date.

// sortReminders orders the due list soonest first (most overdue at the top).
func sortReminders(items []*jsonx.OrderedMap) {
	sort.SliceStable(items, func(i, j int) bool {
		a, _ := items[i].Get("days_left")
		b, _ := items[j].Get("days_left")
		ai, _ := a.(int)
		bi, _ := b.(int)
		return ai < bi
	})
}
