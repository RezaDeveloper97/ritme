package facts

import (
	"context"

	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/postpartum/guide"
)

// Postpartum facts: the 1-based week after birth (postpartum guide StatusOn, the week the postpartum screens show),
// only while the user is in postpartum mode. Absent without a birth date or with a birth date after the target day.

// PostpartumSource reads the user's birth date; ok is false when she is not in postpartum mode or has none.
type PostpartumSource interface {
	PostpartumBirth(ctx context.Context) (birth civildate.Date, ok bool, err error)
}

// GroupPostpartum is the postpartum producer group.
const GroupPostpartum = "postpartum"

func init() {
	Register(Def{Name: "postpartum_week", Type: TypeInt, Unit: "week", Group: GroupPostpartum, MemberSafe: true,
		Description: desc("هفته بعد از زایمان (از ۱)", "The week after birth (from 1).")})
	RegisterGroup(GroupPostpartum, func(ctx context.Context, f *Facts) (Values, error) {
		if f.src.Postpartum == nil {
			return nil, nil
		}
		birth, ok, err := f.src.Postpartum.PostpartumBirth(ctx)
		if err != nil || !ok || birth.After(f.today) {
			return nil, err
		}
		return Values{"postpartum_week": float64(guide.StatusOn(birth, f.today).Week)}, nil
	})
}

// Postpartum alert facts (D-216 follow-up, route 2): the day's recovery red flags and the due mood check-in, so the
// postpartum alerts are message rules (rule_key pp.<name>, internal/messages/ppmessages). Detection stays the
// postpartum screens' own (postpartum.Recovery.AlertsOn with the clinical config, postpartum.ScheduleOn); the rules
// decide what is said and where.
//
// Both facts are present whenever the input is: a user outside postpartum mode gets the «nothing» input (no flags, no
// check-in), so her open pp.* rows resolve; without an input both are absent.

// PostpartumAlertInput is one user's postpartum alert input on the target day.
type PostpartumAlertInput struct {
	// Flags are the recovery alert keys today's log raises (PostpartumFlags; empty outside postpartum mode).
	Flags []string
	// CheckinDue is the mood check-in due today: short | full, "" = none.
	CheckinDue string
}

// PostpartumAlertSource reads a user's postpartum alert input on day (nil = no input: both facts absent). Any Sources
// field that also implements it produces the group (messages.StoreSource, the feed's and the jobs' source).
type PostpartumAlertSource interface {
	PostpartumAlertInput(ctx context.Context, day civildate.Date) (*PostpartumAlertInput, error)
}

// GroupPostpartumAlerts is the postpartum alert producer group.
const GroupPostpartumAlerts = "postpartum_alerts"

// Postpartum alert fact names.
const (
	PostpartumRecoveryFlags = "pp.recovery_flags"
	PostpartumCheckinDue    = "pp.checkin_due"
)

// PostpartumFlags are the values of pp.recovery_flags: the urgent red flags (guide.RedFlagAlerts), then the lochia
// warnings.
var PostpartumFlags = []string{guide.AlertFever, guide.AlertPadPerHour, guide.AlertSeverePain, guide.AlertBreathless,
	guide.AlertHeavyBleeding, guide.AlertLargeClots}

// PostpartumCheckins are the values of pp.checkin_due.
var PostpartumCheckins = []string{"none", "short", "full"}

func init() {
	g := GroupPostpartumAlerts
	Register(
		Def{Name: PostpartumRecoveryFlags, Type: TypeSet, Enum: PostpartumFlags, Group: g, Description: desc(
			"نشانه\u200cهای هشدار ثبت امروزِ بهبودی پس از زایمان (تب، پد در کمتر از یک ساعت، درد شدید، تنگی نفس، خون\u200cریزی زیاد، لختهٔ بزرگ)",
			"Today's postpartum recovery warning signs (fever, a pad within an hour, severe pain, breathlessness, heavy bleeding, large clots).")},
		Def{Name: PostpartumCheckinDue, Type: TypeEnum, Enum: PostpartumCheckins, Group: g, Description: desc(
			"چک\u200cاین حال روحی که امروز وقتش است (short: سه\u200cسؤالی، full: ده\u200cسؤالی، none: هیچ)",
			"The mood check-in due today (short: 3 questions, full: 10 questions, none).")},
	)
	RegisterGroup(g, func(ctx context.Context, f *Facts) (Values, error) {
		src, ok := sourceOf[PostpartumAlertSource](f.src)
		if !ok {
			return nil, nil
		}
		in, err := src.PostpartumAlertInput(ctx, f.today)
		if err != nil || in == nil {
			return nil, err
		}
		return PostpartumAlertValues(in), nil
	})
}

// PostpartumAlertValues are the postpartum alert facts of in.
func PostpartumAlertValues(in *PostpartumAlertInput) Values {
	flags := append([]string{}, in.Flags...)
	due := in.CheckinDue
	if due == "" {
		due = "none"
	}
	return Values{PostpartumRecoveryFlags: flags, PostpartumCheckinDue: due}
}
