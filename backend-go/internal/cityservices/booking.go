package cityservices

// CB-DIR-03 (mother & child directory, boards nbl_Dir_Book / Booked / MyBookings, docs/canvas-build/directory.md):
// the user side of a directory booking, built ON bloom's B-N10-05 booking routes and `city_service_bookings` rows —
// there is no parallel /directory/bookings family. A booking is still a REQUEST the Ritme team confirms in admin
// (DECISIONS #13): never auto-confirmed, no payment.
//
//   - Create: bloom's body plus optional service_id / slot_id / child_id. A slot seat is held in the same transaction
//     as the insert (`SELECT … FOR UPDATE` on the slot, then booked_count + 1), so two mothers can never take the last
//     seat; a cancelled / rejected / rescheduled booking gives its seat back. child_id must be the caller's own child
//     (bloom `children`), and must fit the service's age bounds on the slot's day.
//   - Upcoming / past («پیش رو» / «گذشته»), one booking, cancel within the place's cancel_free_hours, a reschedule
//     request (back to `requested`), one moderated review per completed booking, a wrong-information report.
//
// Owner-scoped everywhere: every booking query carries `user_id = ?`, anyone else's id is a 404. Logs carry ids only.

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/ritme/backend-go/internal/cityservices/store"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

// Booking scopes of GET /city-services/bookings.
const (
	ScopeUpcoming = "upcoming"
	ScopePast     = "past"
)

// Review statuses: a new review waits for moderation (CB-DIR-05 publishes or hides it); only published ones are public.
const (
	ReviewPending   = "pending"
	ReviewPublished = "published"
	ReviewHidden    = "hidden"
)

// ReportReasons are the «گزارش اطلاعات نادرست» reason codes (docs/canvas-build/directory.md).
var ReportReasons = []string{"wrong_info", "closed", "wrong_location", "other"}

// Who cancelled a booking.
const (
	CancelledByUser  = "user"
	CancelledByAdmin = "admin"
)

// Directory booking errors (the handler maps each to a field message).
var (
	ErrSlotUnavailable = errors.New("cityservices: slot unavailable") // closed, past, or of another place / service
	ErrSlotFull        = errors.New("cityservices: slot full")
	ErrNotOpen         = errors.New("cityservices: booking no longer open")
	ErrAlreadyReviewed = errors.New("cityservices: already reviewed")
	ErrSlotTaken       = errors.New("cityservices: user already holds this slot")              // a seat per mother and slot
	ErrAlreadyOpen     = errors.New("cityservices: user already has an open day request here") // bloom: one per venue
	ErrTooManyOpen     = errors.New("cityservices: too many open bookings")                    // MaxOpenBookings
)

// BookingDir holds a booking's directory columns (CB-DIR-01) and its joined service / slot / child / review.
// Zero values = a bloom-era request.
type BookingDir struct {
	Code            sql.NullString
	ServiceID       sql.NullInt64
	SlotID          sql.NullInt64
	ChildID         sql.NullInt64
	PriceToman      sql.NullInt64
	ConfirmedAt     sql.NullTime
	CancelledAt     sql.NullTime
	CancelledBy     sql.NullString
	CompletedAt     sql.NullTime
	ServiceName     sql.NullString
	ServiceDuration sql.NullInt64
	SlotStartsAt    sql.NullTime
	SlotEndsAt      sql.NullTime
	ChildName       sql.NullString
	ChildBirth      sql.NullTime
	PlaceLat        sql.NullFloat64
	PlaceLng        sql.NullFloat64
	CancelFreeHours sql.NullInt64
	CancelPolicy    sql.NullString
	ReviewID        sql.NullInt64
	ReviewRating    sql.NullInt64
	ReviewStatus    sql.NullString
}

// wall reads a DATETIME (Tehran wall clock) as a Tehran instant whatever location the driver scanned it in.
func wall(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, civildate.Tehran)
}

// StartsAt is the booked slot's start (Tehran), zero for a request without a slot.
func (b Booking) StartsAt() (time.Time, bool) {
	if !b.SlotStartsAt.Valid {
		return time.Time{}, false
	}
	return wall(b.SlotStartsAt.Time), true
}

// IsOpen reports a requested / confirmed booking.
func (b Booking) IsOpen() bool { return b.Status == StatusRequested || b.Status == StatusConfirmed }

// IsUpcoming reports an open booking whose slot (or, without one, preferred day) is not over yet.
func (b Booking) IsUpcoming(now time.Time) bool {
	if !b.IsOpen() {
		return false
	}
	if at, ok := b.StartsAt(); ok {
		return !now.After(at)
	}
	return !b.PreferredDate.Before(civildate.FromTime(now.In(civildate.Tehran)))
}

// CancelFreeUntil is the end of the free-cancellation window: the slot start minus the place's cancel_free_hours.
// ok is false without a slot or without a policy.
func (b Booking) CancelFreeUntil() (time.Time, bool) {
	at, ok := b.StartsAt()
	if !ok || !b.CancelFreeHours.Valid {
		return time.Time{}, false
	}
	return at.Add(-time.Duration(b.CancelFreeHours.Int64) * time.Hour), true
}

// CancelState is why a booking can or cannot be cancelled now.
type CancelState int

// Cancel states.
const (
	CancelAllowed      CancelState = iota
	CancelClosed                   // decided (rejected / cancelled / completed) or its slot already started
	CancelWindowPassed             // confirmed and inside the place's no-free-cancellation window
)

// CancelStateAt applies the cancel rules: an open booking can be cancelled until its slot starts; once the Ritme team
// has confirmed it, only until `cancel_free_hours` before the start (the place's policy — there is no fee to charge,
// so after the window she contacts the place instead). A bloom request without a slot keeps bloom's rule.
func (b Booking) CancelStateAt(now time.Time) CancelState {
	if !b.IsOpen() {
		return CancelClosed
	}
	at, ok := b.StartsAt()
	if !ok {
		return CancelAllowed
	}
	if !now.Before(at) {
		return CancelClosed
	}
	if until, ok := b.CancelFreeUntil(); ok && b.Status == StatusConfirmed && !now.Before(until) {
		return CancelWindowPassed
	}
	return CancelAllowed
}

// CanReschedule: an open slot booking that could still be cancelled may ask for another time.
func (b Booking) CanReschedule(now time.Time) bool {
	return b.SlotID.Valid && b.CancelStateAt(now) == CancelAllowed
}

// CanReview: a completed booking without a review.
func (b Booking) CanReview() bool { return b.Status == StatusCompleted && !b.ReviewID.Valid }

// BookedChild is the booking's own child (nil without one, or when the child row is gone or not the owner's).
func (b Booking) BookedChild() *Child {
	if !b.ChildID.Valid || b.ChildID.Int64 <= 0 || !b.ChildName.Valid || !b.ChildBirth.Valid {
		return nil
	}
	return &Child{ID: uint64(b.ChildID.Int64), Name: b.ChildName.String, //nolint:gosec // G115: checked positive
		Birth: civildate.FromTime(b.ChildBirth.Time)}
}

// ChildAgeMonths is the booked child's age in completed months on the booking day (-1 without a child).
func (b Booking) ChildAgeMonths() int {
	if !b.ChildBirth.Valid {
		return -1
	}
	return AgeMonthsOn(civildate.FromTime(b.ChildBirth.Time), b.PreferredDate)
}

// AgeMonthsOn is the age in completed calendar months of someone born on birth, on day on (0 before the birth).
func AgeMonthsOn(birth, on civildate.Date) int {
	if on.Before(birth) {
		return 0
	}
	m := (on.Year-birth.Year)*12 + int(on.Month) - int(birth.Month)
	if on.Day < birth.Day {
		m--
	}
	return max(m, 0)
}

// AgeFits reports whether ageMonths is inside a service's optional bounds.
func AgeFits(v Service, ageMonths int) bool {
	if v.AgeMinMonths.Valid && int64(ageMonths) < v.AgeMinMonths.Int64 {
		return false
	}
	return !v.AgeMaxMonths.Valid || int64(ageMonths) <= v.AgeMaxMonths.Int64
}

// ---------------------------------------------------------------------------
// Reads

// UserBookingsScoped lists the caller's bookings: upcoming soonest first, past latest first, "" = bloom's order.
func (s *Store) UserBookingsScoped(ctx context.Context, userID uint64, scope string, now time.Time) ([]Booking, error) {
	today := civildate.FromTime(now.In(civildate.Tehran))
	switch scope {
	case ScopeUpcoming:
		rows, err := s.q.UserBookingsUpcoming(ctx, store.UserBookingsUpcomingParams{UserID: userID, Now: now, Today: today,
			Limit: maxBookingsShown})
		if err != nil {
			return nil, fmt.Errorf("cityservices: bookings: %w", err)
		}
		return mapRows(rows, func(r store.UserBookingsUpcomingRow) Booking { return fromBooking(bookingRow(r)) }), nil
	case ScopePast:
		rows, err := s.q.UserBookingsPast(ctx, store.UserBookingsPastParams{UserID: userID, Now: now, Today: today,
			Limit: maxBookingsShown})
		if err != nil {
			return nil, fmt.Errorf("cityservices: bookings: %w", err)
		}
		return mapRows(rows, func(r store.UserBookingsPastRow) Booking { return fromBooking(bookingRow(r)) }), nil
	}
	return s.UserBookings(ctx, userID)
}

// BookingCounts counts the caller's upcoming and past bookings («پیش رو · ۲»).
func (s *Store) BookingCounts(ctx context.Context, userID uint64, now time.Time) (upcoming, past int, err error) {
	r, err := s.q.BookingCounts(ctx, store.BookingCountsParams{Now: now, Today: civildate.FromTime(now.In(civildate.Tehran)),
		UserID: userID})
	return int(r.Upcoming), int(r.Past), err
}

// Child is the caller's own child (bloom `children`), first name and birth day only.
type Child struct {
	ID    uint64
	Name  string
	Birth civildate.Date
}

// UserChild is one child of ownerID (ErrNotFound for anyone else's).
func (s *Store) UserChild(ctx context.Context, ownerID, id uint64) (Child, error) {
	r, err := s.q.UserChild(ctx, store.UserChildParams{ID: id, OwnerID: ownerID})
	if errors.Is(err, sql.ErrNoRows) {
		return Child{}, ErrNotFound
	}
	return Child{ID: r.ID, Name: r.Name, Birth: r.BirthDate}, err
}

// UserContact is the account's display name and mobile (the default contact of a request).
func (s *Store) UserContact(ctx context.Context, userID uint64) (name, mobile string, err error) {
	r, err := s.q.UserContact(ctx, userID)
	return r.Name.String, r.Mobile.String, err
}

// ActiveServiceRow is an active service of listingID (ErrNotFound otherwise).
func (s *Store) ActiveServiceRow(ctx context.Context, listingID, id uint64) (Service, error) {
	r, err := s.q.ActiveServiceRow(ctx, store.ActiveServiceRowParams{ID: id, ListingID: listingID})
	if errors.Is(err, sql.ErrNoRows) {
		return Service{}, ErrNotFound
	}
	return fromService(serviceRow(r)), err
}

// BookableSlot is a future open slot of listingID whose service (if any) is active (ErrSlotUnavailable otherwise).
// Seats are NOT checked here — the transaction does.
func (s *Store) BookableSlot(ctx context.Context, listingID, id uint64, now time.Time) (Slot, error) {
	r, err := s.q.BookableSlot(ctx, store.BookableSlotParams{ID: id, ListingID: listingID, Now: now})
	if errors.Is(err, sql.ErrNoRows) {
		return Slot{}, ErrSlotUnavailable
	}
	return fromSlot(slotRow(r)), err
}

// ---------------------------------------------------------------------------
// Writes

// DirBooking are the CB-DIR-03 extras of a new request.
type DirBooking struct {
	ServiceID  sql.NullInt64
	SlotID     sql.NullInt64
	ChildID    sql.NullInt64
	PriceToman sql.NullInt64
}

// bookingCodeAlphabet has no 0/O/1/I (read over the phone); 8 symbols = 40 random bits, retried on a clash.
const bookingCodeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

// NewBookingCode returns a fresh user-visible booking code.
func NewBookingCode() (string, error) {
	var b strings.Builder
	n := big.NewInt(int64(len(bookingCodeAlphabet)))
	for range 8 {
		x, err := rand.Int(rand.Reader, n)
		if err != nil {
			return "", err
		}
		b.WriteByte(bookingCodeAlphabet[x.Int64()])
	}
	return b.String(), nil
}

func isDuplicate(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}

// takeSeat locks the slot row and takes one seat; ErrSlotUnavailable / ErrSlotFull when it cannot.
func takeSeat(ctx context.Context, q *store.Queries, listingID, slotID uint64, now time.Time) error {
	r, err := q.LockSlot(ctx, store.LockSlotParams{ID: slotID, ListingID: listingID})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrSlotUnavailable
	}
	if err != nil {
		return fmt.Errorf("cityservices: lock slot: %w", err)
	}
	if r.Status != "open" || !wall(r.StartsAt).After(now) {
		return ErrSlotUnavailable
	}
	if r.BookedCount >= r.Capacity {
		return ErrSlotFull
	}
	if err := q.TakeSeat(ctx, store.TakeSeatParams{UpdatedAt: at(now), ID: slotID}); err != nil {
		return fmt.Errorf("cityservices: take seat: %w", err)
	}
	return nil
}

// releaseSeat gives one seat back (never below zero).
func releaseSeat(ctx context.Context, q *store.Queries, slotID sql.NullInt64, now time.Time) error {
	if !slotID.Valid {
		return nil
	}
	return q.ReleaseSeat(ctx, store.ReleaseSeatParams{UpdatedAt: at(now), ID: uint64(slotID.Int64)}) //nolint:gosec // G115: ids are positive
}

// inTx runs fn in one transaction with the queries bound to it.
func (s *Store) inTx(ctx context.Context, fn func(tx *sql.Tx, q *store.Queries) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx, s.q.WithTx(tx)); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// CreateDirBooking stores a request in status requested with a fresh code, holding a seat of its slot (if any) in
// the same transaction, and returns it. ErrSlotUnavailable / ErrSlotFull when the seat cannot be taken.
//
// The per-user guards run inside the transaction (security audit L1): the user row is locked first, so two parallel
// requests of one mother are serialized and the second one counts the first one's booking. ErrSlotTaken (she already
// holds this slot), ErrAlreadyOpen (bloom: one open day request per venue), ErrTooManyOpen (MaxOpenBookings from
// today on).
func (s *Store) CreateDirBooking(ctx context.Context, userID uint64, in NewBooking, d DirBooking, today civildate.Date,
	now time.Time) (Booking, error) {
	var id int64
	err := s.inTx(ctx, func(_ *sql.Tx, q *store.Queries) error {
		if _, err := q.LockUser(ctx, userID); err != nil {
			return fmt.Errorf("cityservices: lock user: %w", err)
		}
		if d.SlotID.Valid {
			if err := takeSeat(ctx, q, in.ListingID, uint64(d.SlotID.Int64), now); err != nil { //nolint:gosec // G115: ids are positive
				return err
			}
			n, err := q.CountOpenOnSlot(ctx, store.CountOpenOnSlotParams{UserID: userID, SlotID: d.SlotID})
			if err != nil {
				return fmt.Errorf("cityservices: open on slot: %w", err)
			}
			if n > 0 {
				return ErrSlotTaken
			}
		}
		open, err := q.OpenBookingCounts(ctx, store.OpenBookingCountsParams{ListingID: in.ListingID, UserID: userID, Today: today})
		if err != nil {
			return fmt.Errorf("cityservices: open bookings: %w", err)
		}
		if !d.SlotID.Valid && open.ForListing > 0 {
			return ErrAlreadyOpen
		}
		if open.Total >= MaxOpenBookings {
			return ErrTooManyOpen
		}
		for range 5 {
			code, err := NewBookingCode()
			if err != nil {
				return err
			}
			id, err = q.InsertBooking(ctx, store.InsertBookingParams{UserID: userID, ListingID: in.ListingID,
				ContactName: in.ContactName, ContactPhone: in.ContactPhone, PreferredDate: in.PreferredDate,
				ChildAgeRange: in.ChildAgeRange, Note: in.Note, Code: sql.NullString{String: code, Valid: true},
				ServiceID: d.ServiceID, SlotID: d.SlotID, ChildID: d.ChildID, PriceToman: to32(d.PriceToman),
				CreatedAt: at(now), UpdatedAt: at(now)})
			if isDuplicate(err) {
				continue // a code clash (40 random bits): draw again
			}
			if err != nil {
				return fmt.Errorf("cityservices: create booking: %w", err)
			}
			return nil
		}
		return errors.New("cityservices: no free booking code")
	})
	if err != nil {
		return Booking{}, err
	}
	return s.UserBooking(ctx, userID, uint64(id)) //nolint:gosec // G115: auto-increment ids are positive
}

// CancelOwnBooking cancels the caller's open booking (still in status from) and gives its seat back; false when the
// row moved meanwhile.
func (s *Store) CancelOwnBooking(ctx context.Context, userID uint64, b Booking, now time.Time) (bool, error) {
	done := false
	err := s.inTx(ctx, func(_ *sql.Tx, q *store.Queries) error {
		n, err := q.CancelOwnBooking(ctx, store.CancelOwnBookingParams{Now: at(now),
			CancelledBy: sql.NullString{String: CancelledByUser, Valid: true}, ID: b.ID, UserID: userID, Status: b.Status})
		if err != nil {
			return fmt.Errorf("cityservices: cancel: %w", err)
		}
		if n == 0 {
			return nil
		}
		done = true
		return releaseSeat(ctx, q, b.SlotID, now)
	})
	return done, err
}

// Reschedule moves the caller's open booking to another slot of the same place: the new seat is taken and the old one
// given back in one transaction, and the booking goes back to `requested` (the Ritme team confirms the new time).
// ErrSlotTaken when she already holds the new slot with another open booking (the create rule: one seat per mother and
// slot); the user row is locked first, as in CreateDirBooking, so the check cannot race a parallel create.
func (s *Store) Reschedule(ctx context.Context, userID uint64, b Booking, slot Slot, now time.Time) error {
	return s.inTx(ctx, func(_ *sql.Tx, q *store.Queries) error {
		if _, err := q.LockUser(ctx, userID); err != nil {
			return fmt.Errorf("cityservices: lock user: %w", err)
		}
		if err := takeSeat(ctx, q, b.ListingID, slot.ID, now); err != nil {
			return err
		}
		n, err := q.CountOpenOnSlot(ctx, store.CountOpenOnSlotParams{UserID: userID, SlotID: validID(slot.ID), ExceptID: b.ID})
		if err != nil {
			return fmt.Errorf("cityservices: open on slot: %w", err)
		}
		if n > 0 {
			return ErrSlotTaken
		}
		n, err = q.RescheduleBooking(ctx, store.RescheduleBookingParams{NewSlotID: validID(slot.ID),
			PreferredDate: civildate.FromTime(wall(slot.StartsAt)), UpdatedAt: at(now), ID: b.ID, UserID: userID,
			Status: b.Status, OldSlotID: b.SlotID})
		if err != nil {
			return fmt.Errorf("cityservices: reschedule: %w", err)
		}
		if n == 0 {
			return ErrNotOpen
		}
		return releaseSeat(ctx, q, b.SlotID, now)
	})
}

// NewReview is a validated review.
type NewReview struct {
	Rating                             int
	Cleanliness, Instructor, Amenities sql.NullInt64
	Body                               sql.NullString
}

// CreateReview stores the review of a completed booking in status pending (moderated before it is public).
// ErrAlreadyReviewed when the booking has one (booking_id is unique).
func (s *Store) CreateReview(ctx context.Context, userID uint64, b Booking, in NewReview, now time.Time) (uint64, error) {
	res, err := s.q.InsertReview(ctx, store.InsertReviewParams{Rating: uint8(in.Rating), //nolint:gosec // G115: validated 1..5
		ScoreCleanliness: to16(in.Cleanliness), ScoreInstructor: to16(in.Instructor), ScoreAmenities: to16(in.Amenities),
		Body: in.Body, Status: ReviewPending, CreatedAt: at(now), UpdatedAt: at(now), BookingID: b.ID, UserID: userID})
	if isDuplicate(err) {
		return 0, ErrAlreadyReviewed
	}
	if err != nil {
		return 0, fmt.Errorf("cityservices: review: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ErrNotOpen
	}
	id, err := res.LastInsertId()
	return uint64(id), err //nolint:gosec // G115: auto-increment ids are positive
}

// OpenReport reports whether the caller already has an open report about the place.
func (s *Store) OpenReport(ctx context.Context, userID, listingID uint64) (bool, error) {
	n, err := s.q.CountOpenReports(ctx, store.CountOpenReportsParams{UserID: validID(userID), ListingID: listingID})
	return n > 0, err
}

// CreateReport stores a wrong-information report (worked in admin).
func (s *Store) CreateReport(ctx context.Context, userID, listingID uint64, reason string, note sql.NullString, now time.Time) (uint64, error) {
	id, err := s.q.InsertReport(ctx, store.InsertReportParams{ListingID: listingID, UserID: validID(userID), Reason: reason,
		Note: note, CreatedAt: at(now), UpdatedAt: at(now)})
	if err != nil {
		return 0, fmt.Errorf("cityservices: report: %w", err)
	}
	return uint64(id), nil //nolint:gosec // G115: auto-increment ids are positive
}
