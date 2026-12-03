package pregnancy

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/ritme/backend-go/internal/cycle/metrics"
	cycleservice "github.com/ritme/backend-go/internal/cycle/service"
	cyclestore "github.com/ritme/backend-go/internal/cycle/store"
	"github.com/ritme/backend-go/internal/enums"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/pregnancy/calc"
	"github.com/ritme/backend-go/internal/pregnancy/store"
	v2 "github.com/ritme/backend-go/internal/pregnancy/v2"
)

// CycleLength is the cycle-length source of the optional due-date correction (calc.CycleLength).
type CycleLength = calc.CycleLength

// CycleLengthOf is the one cycle-length source of the optional EDD correction (T-M10-18c, D-169, finding BE05-6): the
// cycle engine's effective cycle length (confirmed history → profile, «خودکار از داده‌ها» honoured), 0 when it only
// has the system default. It moves the due date only while pregnancy.edd.cycle_correction is enabled
// (calc.EDDFromLMP). The v1 handlers, the v2 service and the scan paths (CurrentDue, applyScan) all read it.
func CycleLengthOf(db cyclestore.DBTX) CycleLength {
	cq := cyclestore.New(db)
	return func(ctx context.Context, userID uint64) (int, error) {
		var profile *cyclestore.UserProfile
		manual := false
		p, err := cq.GetEngineProfileByUserID(ctx, userID)
		switch {
		case err == nil:
			profile = &p.UserProfile
			manual = !p.LengthsAuto
		case !errors.Is(err, sql.ErrNoRows):
			return 0, fmt.Errorf("pregnancy: cycle profile: %w", err)
		}
		rows, err := cq.ListCycleHistoriesNewestFirst(ctx, userID)
		if err != nil {
			return 0, fmt.Errorf("pregnancy: cycle histories: %w", err)
		}
		engineProfile := cycleservice.ProfileFromRow(profile)
		if engineProfile != nil {
			engineProfile.LengthsManual = manual
		}
		m := metrics.Calculate(cycleservice.HistoriesFromRows(rows), engineProfile)
		if m.CycleLengthSource == enums.EffectiveSourceDefault {
			return 0, nil
		}
		return m.EffectiveCycleLength, nil
	}
}

// cycleLengthOn is CycleLengthOf over q's connection (a transaction when q runs on one); nil for a querier without one
// (a test double: no correction).
func cycleLengthOn(q store.Querier) CycleLength {
	if qq, ok := q.(*store.Queries); ok {
		return CycleLengthOf(qq.Conn())
	}
	return nil
}

// CurrentDue is the profile's due date as the one dating resolver (calc.NewFor) gives it on today, the cycle-length
// correction read through q (ok false without dating data).
func CurrentDue(ctx context.Context, q store.Querier, p *store.PregnancyProfile, today civildate.Date,
) (civildate.Date, bool, error) {
	c, err := calc.NewFor(ctx, p, "en", today, cycleLengthOn(q))
	if err != nil {
		return civildate.Date{}, false, err
	}
	due, ok := c.EDDDate()
	return due, ok, nil
}

// ResolveDating is v2.ResolveFor with the cycle-length source read through q (calc.NewFor reads it only for an
// LMP-dated profile while pregnancy.edd.cycle_correction is on): every surface that shows the due date (analysis,
// the day log, …) gets the same date as /pregnancy/status and v2 Today (finding BE05-6).
func ResolveDating(ctx context.Context, q store.Querier, p *store.PregnancyProfile, today civildate.Date,
) (v2.Dating, bool, error) {
	return v2.ResolveFor(ctx, p, today, cycleLengthOn(q))
}
