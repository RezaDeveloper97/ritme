package analysis

import (
	"github.com/ritme/backend-go/internal/cycle/insights"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/jsonx"
)

// Status codes of the FIGO checks.
const (
	StatusNormal     = "normal"
	StatusFrequent   = "frequent"   // median cycle < 24 days
	StatusInfrequent = "infrequent" // median cycle > 38 days
	StatusProlonged  = "prolonged"  // median period > 8 days

	RegularityRegular       = "regular"
	RegularityIrregular     = "irregular"
	RegularityNotEnoughData = "not_enough_data"
	// RegularityInsufficientData is the v6 spelling (the engine's cycle_regularity, D-129).
	RegularityInsufficientData = "insufficient_data"
)

// CycleRow is one completed cycle of the window.
type CycleRow struct {
	Start, End civildate.Date
	Length     int
	PeriodDays int // 0 = no closed, plausible bleed logged
	InFIGO     bool
	// Counted: feeds the median and the variation. Excluded is why not: "implausible" (outside 21–45 d —
	// usually a missed log) or "outlier" (the window's single cycle further than the FIGO variation
	// limit from the median of the others, An_Cycle's «… در میانه لحاظ نشده است»).
	Counted  bool
	Excluded string
}

// Exclusion reasons.
const (
	ExcludedImplausible = "implausible"
	ExcludedOutlier     = "outlier"
)

// markOutlier excludes a lone outlier: when exactly one counted cycle lies further than limit days from
// the median of the other counted cycles, it is shown but left out of the median and the variation.
// Two or more such cycles are the user's real variability and all stay counted.
func markOutlier(rows []CycleRow, limit int) {
	var counted []int
	for i, r := range rows {
		if r.Counted {
			counted = append(counted, i)
		}
	}
	if len(counted) < MinPatternCycles+1 { // the rest must still form a pattern
		return
	}
	outlier := -1
	for _, i := range counted {
		var others []int
		for _, j := range counted {
			if j != i {
				others = append(others, rows[j].Length)
			}
		}
		m := insights.Median(others)
		if d := rows[i].Length - *m; d > limit || -d > limit {
			if outlier >= 0 {
				return // more than one: real variability
			}
			outlier = i
		}
	}
	if outlier >= 0 {
		rows[outlier].Counted, rows[outlier].Excluded = false, ExcludedOutlier
	}
}

// CycleReport is GET /analysis/cycle (and the hub's cycle card).
type CycleReport struct {
	BasedOn                   int // the counted cycles (Cycles[i].Counted)
	MedianCycle, MedianPeriod *int
	CycleStatus, PeriodStatus string // "" without a median
	// Variation is shortest-to-longest of the counted lengths (nil below MinPatternCycles).
	Variation      *int
	VariationLimit int
	Regularity     string
	Applies        bool
	FIGO           FIGO // the ranges valid on the report day (B-N9-11)
	Typical        Layout
	Current        *Cycle
	CurrentDay     int
	Cycles         []CycleRow // newest first
}

// Ready: the per-cycle bars are a trend (≥ MinTrendPoints cycles).
func (r CycleReport) Ready() bool { return r.BasedOn >= P.CycleLengthMinCycles }

// BuildCycle computes the cycle report of the range.
func BuildCycle(in *Input) CycleReport {
	age := in.Age()
	figo := FIGOOn(in.Today)
	out := CycleReport{
		VariationLimit: figo.VariationLimit(age), Applies: FIGOApplies(age), Regularity: RegularityNotEnoughData,
		FIGO: figo, Cycles: []CycleRow{},
	}
	window := in.windowCycles()
	var lens, bleeds []int
	for i := len(window) - 1; i >= 0; i-- {
		c := window[i]
		row := CycleRow{
			Start: c.Start, End: c.End(in.Today), Length: c.Length, PeriodDays: c.PeriodDays,
			InFIGO: c.Length >= figo.CycleMin && c.Length <= figo.CycleMax, Counted: insights.ValidCycleLength(c.Length),
		}
		if !row.Counted {
			row.Excluded = ExcludedImplausible
		}
		if c.Skipped {
			row.Counted, row.Excluded = false, ExcludedSkipped
		}
		if c.PeriodDays > 0 {
			bleeds = append(bleeds, c.PeriodDays)
		}
		out.Cycles = append(out.Cycles, row)
	}
	if in.Engine == nil {
		markOutlier(out.Cycles, out.VariationLimit) // v6: no outlier exclusion (E-09)
	}
	for _, row := range out.Cycles {
		if row.Counted {
			lens = append(lens, row.Length)
		}
	}
	// based_on_cycles is the cycles the median counts, after the implausible / skipped / outlier exclusions (BE03-3):
	// Ready(), the hubs' readiness ETA and the client's «N more cycles» all read it as the counted cycles. Every row
	// stays in Cycles with its Excluded reason.
	out.BasedOn = len(lens)
	if cur, ok := in.currentCycle(); ok {
		out.Current = &cur
		out.CurrentDay = cur.Start.DiffDays(in.Today) + 1
		if cur.PeriodDays > 0 && !cur.Start.Before(in.Range.From) {
			bleeds = append(bleeds, cur.PeriodDays)
		}
	}
	out.MedianCycle = insights.Median(lens)
	out.MedianPeriod = insights.Median(bleeds)
	if m := out.MedianCycle; m != nil {
		switch {
		case *m < figo.CycleMin:
			out.CycleStatus = StatusFrequent
		case *m > figo.CycleMax:
			out.CycleStatus = StatusInfrequent
		default:
			out.CycleStatus = StatusNormal
		}
	}
	if m := out.MedianPeriod; m != nil {
		out.PeriodStatus = StatusNormal
		if *m > figo.PeriodMax {
			out.PeriodStatus = StatusProlonged
		}
	}
	if in.Engine != nil {
		ref := in.Today // as of the report's end (the monthly report's month), never after today
		if !in.Range.To.IsZero() && in.Range.To.Before(ref) {
			ref = in.Range.To
		}
		out.Regularity, out.Variation, out.VariationLimit = in.engineRegularity(ref)
	} else if reg := in.regularityLengths(out.Cycles); len(reg) >= P.RegularityMinCycles {
		lo, hi := reg[0], reg[0]
		for _, n := range reg {
			lo, hi = min(lo, n), max(hi, n)
		}
		out.Variation = intPtr(hi - lo)
		out.Regularity = RegularityRegular
		if hi-lo > out.VariationLimit {
			out.Regularity = RegularityIrregular
		}
	}
	typCycle, typPeriod := in.typical()
	out.Typical = NewLayout(typCycle, typPeriod)
	return out
}

// regularityLengths are the counted cycle lengths the v1 regularity verdict reads (§4.1, D-175): cycles that started
// within P.RegularityMonths months before the report day (the v6 engine applies its own window).
func (in *Input) regularityLengths(rows []CycleRow) []int {
	ref := in.Today
	if !in.Range.To.IsZero() && in.Range.To.Before(ref) {
		ref = in.Range.To
	}
	from := monthsBack(ref, P.RegularityMonths)
	var out []int
	for _, r := range rows {
		if r.Counted && !r.Start.Before(from) {
			out = append(out, r.Length)
		}
	}
	return out
}

func statusOrNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func dateOrNil(d civildate.Date) any {
	if d.IsZero() {
		return nil
	}
	return d.String()
}

func positiveOrNil(n int) any {
	if n <= 0 {
		return nil
	}
	return n
}

// FIGOJSON is the reference ranges block.
func FIGOJSON(f FIGO, limit int, applies bool) *jsonx.OrderedMap {
	return jsonx.Obj(
		"applies", applies,
		"cycle", jsonx.Obj("min", f.CycleMin, "max", f.CycleMax),
		"period", jsonx.Obj("max", f.PeriodMax),
		"variation", jsonx.Obj("max", limit),
	)
}

// LayoutJSON is a typical cycle's phase split.
func (l Layout) JSON() *jsonx.OrderedMap {
	return jsonx.Obj(
		"cycle_length", l.Length,
		"ovulation_day", l.OvulationDay,
		"fertile_start_day", l.FertileStart,
		"fertile_end_day", l.FertileEnd,
		"days", jsonx.Obj(
			PhasePeriod, l.PeriodDays, PhaseFollicular, l.FollicularDays, PhaseFertile, l.FertileDays,
			PhaseLuteal, l.LutealDays,
		),
	)
}

func (r CycleReport) rowsJSON() []*jsonx.OrderedMap {
	rows := make([]*jsonx.OrderedMap, 0, len(r.Cycles))
	for _, c := range r.Cycles {
		rows = append(rows, jsonx.Obj(
			"start", c.Start.String(), "end", c.End.String(), "length", c.Length,
			"period_days", positiveOrNil(c.PeriodDays), "in_figo_range", c.InFIGO, "counted", c.Counted,
			"excluded", statusOrNil(c.Excluded),
		))
	}
	return rows
}

func (r CycleReport) currentJSON() any {
	if r.Current == nil {
		return nil
	}
	return jsonx.Obj("start", r.Current.Start.String(), "day", r.CurrentDay)
}

// JSON is the `data` of GET /analysis/cycle (range added by the handler).
func (r CycleReport) JSON() *jsonx.OrderedMap {
	return jsonx.Obj(
		"ready", r.Ready(),
		"based_on_cycles", r.BasedOn,
		"figo", FIGOJSON(r.FIGO, r.VariationLimit, r.Applies),
		"cycle_length", jsonx.Obj("median", ptrOrNil(r.MedianCycle), "status", statusOrNil(r.CycleStatus)),
		"period_length", jsonx.Obj("median", ptrOrNil(r.MedianPeriod), "status", statusOrNil(r.PeriodStatus)),
		"variation", jsonx.Obj(
			"days", ptrOrNil(r.Variation), "max", r.VariationLimit, "status", r.Regularity,
			"cycles_needed", MinPatternCycles,
		),
		"typical", r.Typical.JSON(),
		"current", r.currentJSON(),
		"cycles", r.rowsJSON(),
	)
}
