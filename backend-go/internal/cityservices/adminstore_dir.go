package cityservices

// CB-DIR-05 admin store: a place's directory fields, services and slots, review moderation (with the rating
// recompute), the wrong-information report queue and publishing an approved application as a listing (sqlc queries,
// db/queries/cityservices/admin.sql); every child row (service, slot) is read and written WITH its listing id, so an id of another
// place is a 404, never a cross-place write.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ritme/backend-go/internal/cityservices/join"
	joinstore "github.com/ritme/backend-go/internal/cityservices/join/store"
	"github.com/ritme/backend-go/internal/cityservices/store"
)

// Admin errors of CB-DIR-05.
var (
	ErrBelowBooked = errors.New("cityservices: capacity below booked seats")
	ErrMoved       = errors.New("cityservices: row changed meanwhile")
)

// Report statuses (the user side creates `open`).
const (
	ReportOpen      = "open"
	ReportResolved  = "resolved"
	ReportDismissed = "dismissed"
)

// Slot statuses.
const (
	SlotOpen   = "open"
	SlotClosed = "closed"
)

// Value lists of the admin forms.
var (
	ListingStatuses = []string{ListingDraft, ListingPending, ListingPublished, ListingSuspended}
	ReviewStatuses  = []string{ReviewPending, ReviewPublished, ReviewHidden}
	ReportStatuses  = []string{ReportOpen, ReportResolved, ReportDismissed}
	SlotStatuses    = []string{SlotOpen, SlotClosed}
	// AdminModes are the booking modes the team may set: bloom's three plus CB-DIR-01's `online`.
	AdminModes = []string{ModeLink, ModeRequest, ModePhone, ModeOnline}
)

// DirInput is the writable directory part of a listing (PUT …/listings/{id}/directory).
type DirInput struct {
	Status          string
	Verified        bool
	Lat, Lng        sql.NullFloat64
	About           sql.NullString
	AgeRanges       []string
	Amenities       []string
	WeeklyHours     []DayHours
	WebsiteURL      sql.NullString
	CancelFreeHours sql.NullInt64
	CancelPolicy    sql.NullString
	Rules           sql.NullString
}

func jsonList[T any](v []T) sql.NullString {
	if len(v) == 0 {
		return sql.NullString{}
	}
	b, _ := json.Marshal(v) // plain slices of strings / structs of strings and ints
	return sql.NullString{String: string(b), Valid: true}
}

// SaveListingDir writes the directory columns; verified_at keeps its first time while verified stays on.
func (s *Store) SaveListingDir(ctx context.Context, id uint64, in DirInput, now time.Time) error {
	return s.q.SaveListingDir(ctx, store.SaveListingDirParams{Status: in.Status, Verified: in.Verified, Now: at(now),
		Lat: decText(in.Lat), Lng: decText(in.Lng), About: in.About, AgeRanges: jsonList(in.AgeRanges),
		Amenities: jsonList(in.Amenities), WeeklyHours: jsonList(in.WeeklyHours), WebsiteUrl: in.WebsiteURL,
		CancelFreeHours: to16(in.CancelFreeHours), CancelPolicy: in.CancelPolicy, Rules: in.Rules, ID: id})
}

// SetFilePhotos replaces a listing's photo_file_ids (the files themselves stay with their owner).
func (s *Store) SetFilePhotos(ctx context.Context, id uint64, ids []uint64, now time.Time) error {
	return s.q.SetListingFilePhotos(ctx, store.SetListingFilePhotosParams{PhotoFileIds: jsonList(ids), UpdatedAt: at(now),
		ID: id})
}

// CatalogOption is a dir_age_ranges / dir_amenities chip for the admin forms (raw translations).
type CatalogOption struct {
	Code  string
	Title json.RawMessage
}

// CatalogOptions lists a catalog group's active items.
func (s *Store) CatalogOptions(ctx context.Context, group string) ([]CatalogOption, error) {
	rows, err := s.q.CatalogOptions(ctx, group)
	if err != nil {
		return nil, fmt.Errorf("cityservices: catalog: %w", err)
	}
	return mapRows(rows, func(r store.CatalogOptionsRow) CatalogOption {
		o := CatalogOption{Code: r.Code, Title: r.Title}
		if len(r.Title) == 0 {
			o.Title = json.RawMessage("{}")
		}
		return o
	}), nil
}

// ---------------------------------------------------------------------------
// Services

// ServiceRow is a service of any state with its usage.
type ServiceRow struct {
	Service
	SortOrder int
	IsActive  bool
	Slots     int // upcoming-or-past slot rows
	Bookings  int // bookings that name it
}

// ServiceInput is the writable part of a service.
type ServiceInput struct {
	Kind, Name                                            string
	Description, Format                                   sql.NullString
	DurationMinutes, AgeMinMonths, AgeMaxMonths, Capacity sql.NullInt64
	PriceToman, PackageSessions, PackageValidityDays      sql.NullInt64
	SortOrder                                             int32
	IsActive                                              bool
}

// AdminServices lists every service of a listing in display order.
func (s *Store) AdminServices(ctx context.Context, listingID uint64) ([]ServiceRow, error) {
	rows, err := s.q.AdminServices(ctx, listingID)
	if err != nil {
		return nil, fmt.Errorf("cityservices: services: %w", err)
	}
	return mapRows(rows, fromAdminService), nil
}

// AdminService is one service of listingID (ErrNotFound for another place's).
func (s *Store) AdminService(ctx context.Context, listingID, id uint64) (ServiceRow, error) {
	r, err := s.q.AdminService(ctx, store.AdminServiceParams{ID: id, ListingID: listingID})
	if errors.Is(err, sql.ErrNoRows) {
		return ServiceRow{}, ErrNotFound
	}
	return fromAdminService(adminServiceRow(r)), err
}

func insertService(ctx context.Context, q *store.Queries, listingID uint64, in ServiceInput, now time.Time) (uint64, error) {
	n, err := q.InsertService(ctx, store.InsertServiceParams{ListingID: listingID, Kind: in.Kind, Name: in.Name,
		Description: in.Description, Format: in.Format, DurationMinutes: to16(in.DurationMinutes),
		AgeMinMonths: to16(in.AgeMinMonths), AgeMaxMonths: to16(in.AgeMaxMonths), Capacity: to16(in.Capacity),
		PriceToman: to32(in.PriceToman), PackageSessions: to16(in.PackageSessions),
		PackageValidityDays: to16(in.PackageValidityDays), SortOrder: in.SortOrder, IsActive: in.IsActive,
		CreatedAt: at(now), UpdatedAt: at(now)})
	if err != nil {
		return 0, fmt.Errorf("cityservices: insert service: %w", err)
	}
	return uint64(n), nil //nolint:gosec // G115: auto-increment ids are positive
}

// SaveService inserts (id 0) or updates a service of listingID and returns its id.
func (s *Store) SaveService(ctx context.Context, listingID, id uint64, in ServiceInput, now time.Time) (uint64, error) {
	if id == 0 {
		return insertService(ctx, s.q, listingID, in, now)
	}
	err := s.q.UpdateService(ctx, store.UpdateServiceParams{Kind: in.Kind, Name: in.Name, Description: in.Description,
		Format: in.Format, DurationMinutes: to16(in.DurationMinutes), AgeMinMonths: to16(in.AgeMinMonths),
		AgeMaxMonths: to16(in.AgeMaxMonths), Capacity: to16(in.Capacity), PriceToman: to32(in.PriceToman),
		PackageSessions: to16(in.PackageSessions), PackageValidityDays: to16(in.PackageValidityDays),
		SortOrder: in.SortOrder, IsActive: in.IsActive, UpdatedAt: at(now), ID: id, ListingID: listingID})
	return id, err
}

// DeleteService removes a service and its slots; ErrInUse once a booking names it (deactivate it instead).
func (s *Store) DeleteService(ctx context.Context, listingID, id uint64) error {
	n, err := s.q.DeleteUnusedService(ctx, store.DeleteUnusedServiceParams{ID: id, ListingID: listingID, ServiceID: validID(id)})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrInUse
	}
	return nil
}

// ---------------------------------------------------------------------------
// Slots

// SlotRow is a slot of any status.
type SlotRow struct {
	Slot
	Status string
}

// AdminSlots lists a listing's slots in [from, to), earliest first; serviceID 0 = all.
func (s *Store) AdminSlots(ctx context.Context, listingID, serviceID uint64, from, to time.Time, limit int) ([]SlotRow, error) {
	rows, err := s.q.AdminSlots(ctx, store.AdminSlotsParams{ListingID: listingID, FromAt: from, ToAt: to,
		ServiceID: validID(serviceID), Limit: int32(limit)}) //nolint:gosec // G115: limit is a package constant
	if err != nil {
		return nil, fmt.Errorf("cityservices: admin slots: %w", err)
	}
	return mapRows(rows, fromAdminSlot), nil
}

// AdminSlot is one slot of listingID (ErrNotFound for another place's).
func (s *Store) AdminSlot(ctx context.Context, listingID, id uint64) (SlotRow, error) {
	r, err := s.q.AdminSlot(ctx, store.AdminSlotParams{ID: id, ListingID: listingID})
	if errors.Is(err, sql.ErrNoRows) {
		return SlotRow{}, ErrNotFound
	}
	return fromAdminSlot(adminSlotRow(r)), err
}

// NewSlot is one slot to create (Tehran wall clock).
type NewSlot struct {
	StartsAt time.Time
	EndsAt   sql.NullTime
}

// CreateSlots inserts slots of listingID (optionally of one service) with capacity; a slot that already exists at the
// same start for the same service is skipped. Returns how many were created.
func (s *Store) CreateSlots(ctx context.Context, listingID uint64, serviceID sql.NullInt64, slots []NewSlot, capacity int, now time.Time) (int, error) {
	created := 0
	err := s.inTx(ctx, func(_ *sql.Tx, q *store.Queries) error {
		for _, sl := range slots {
			n, err := q.InsertSlotIfFree(ctx, store.InsertSlotIfFreeParams{ListingID: listingID, ServiceID: serviceID,
				StartsAt: sl.StartsAt, EndsAt: sl.EndsAt, Capacity: uint16(capacity), Now: at(now), //nolint:gosec // G115: ≤ MaxSlotCapacity
				SameListingID: listingID, SameStartsAt: sl.StartsAt, SameServiceID: serviceID})
			if err != nil {
				return fmt.Errorf("cityservices: create slot: %w", err)
			}
			created += int(n)
		}
		return nil
	})
	return created, err
}

// UpdateSlot sets a slot's capacity and status. The capacity guard is in the UPDATE itself (booked_count <= the new
// capacity), so it cannot race a booking that takes a seat; ErrBelowBooked when it would cut a booked seat.
func (s *Store) UpdateSlot(ctx context.Context, listingID, id uint64, capacity int, status string, now time.Time) error {
	n, err := s.q.UpdateSlotIfFits(ctx, store.UpdateSlotIfFitsParams{Capacity: uint16(capacity), Status: status, //nolint:gosec // G115: ≤ MaxSlotCapacity
		UpdatedAt: at(now), ID: id, ListingID: listingID})
	if err != nil {
		return err
	}
	if n == 0 {
		if _, err := s.AdminSlot(ctx, listingID, id); err != nil {
			return err
		}
		return ErrBelowBooked
	}
	return nil
}

// DeleteSlot removes an unbooked slot; ErrInUse while it holds a seat or a booking names it (close it instead).
func (s *Store) DeleteSlot(ctx context.Context, listingID, id uint64) error {
	n, err := s.q.DeleteUnusedSlot(ctx, store.DeleteUnusedSlotParams{ID: id, ListingID: listingID, SlotID: validID(id)})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrInUse
	}
	return nil
}

// ---------------------------------------------------------------------------
// Reviews

// AdminReview is a review of any status with its place (the author as a first name only).
type AdminReview struct {
	ID, ListingID, BookingID           uint64
	ListingName                        string
	Rating                             int
	Cleanliness, Instructor, Amenities sql.NullInt64
	Body                               sql.NullString
	Status                             string
	Author                             sql.NullString
	CreatedAt                          sql.NullTime
}

// AdminReviews is one page of reviews (pending first, oldest first; then newest) and the total.
func (s *Store) AdminReviews(ctx context.Context, status string, listingID uint64, limit, offset int) ([]AdminReview, int, error) {
	total, err := s.q.CountAdminReviews(ctx, store.CountAdminReviewsParams{Status: status, ListingID: listingID})
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.q.AdminReviews(ctx, store.AdminReviewsParams{Status: status, ListingID: listingID,
		Limit: int32(limit), Offset: int32(offset)}) //nolint:gosec // G115: page bounds are validated
	if err != nil {
		return nil, 0, fmt.Errorf("cityservices: admin reviews: %w", err)
	}
	return mapRows(rows, fromAdminReview), int(total), nil
}

// AdminReviewByID is one review.
func (s *Store) AdminReviewByID(ctx context.Context, id uint64) (AdminReview, error) {
	r, err := s.q.AdminReview(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminReview{}, ErrNotFound
	}
	return fromAdminReview(adminReviewRow(r)), err
}

// recomputeRating refreshes a listing's rating_avg / rating_count from its published reviews.
func recomputeRating(ctx context.Context, q *store.Queries, listingID uint64) error {
	if err := q.RecomputeRating(ctx, store.RecomputeRatingParams{AvgListingID: listingID, CountListingID: listingID,
		ID: listingID}); err != nil {
		return fmt.Errorf("cityservices: rating: %w", err)
	}
	return nil
}

// ModerateReview moves a review from `from` to `to` (compare-and-set) and recomputes its place's rating in the same
// transaction; ErrMoved when someone else moved it first.
func (s *Store) ModerateReview(ctx context.Context, r AdminReview, to string, now time.Time) error {
	return s.inTx(ctx, func(_ *sql.Tx, q *store.Queries) error {
		n, err := q.ModerateReview(ctx, store.ModerateReviewParams{ToStatus: to, UpdatedAt: at(now), ID: r.ID,
			FromStatus: r.Status})
		if err != nil {
			return fmt.Errorf("cityservices: moderate: %w", err)
		}
		if n == 0 {
			return ErrMoved
		}
		return recomputeRating(ctx, q, r.ListingID)
	})
}

// ---------------------------------------------------------------------------
// Reports

// AdminReport is a wrong-information report with its place (the reporter is never shown).
type AdminReport struct {
	ID, ListingID         uint64
	ListingName           string
	Reason                string
	Note                  sql.NullString
	Status                string
	ResolvedAt, CreatedAt sql.NullTime
}

// AdminReports is one page of reports (open first, oldest first; then newest) and the total.
func (s *Store) AdminReports(ctx context.Context, status string, limit, offset int) ([]AdminReport, int, error) {
	total, err := s.q.CountAdminReports(ctx, store.CountAdminReportsParams{Status: status})
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.q.AdminReports(ctx, store.AdminReportsParams{Status: status, Limit: int32(limit), //nolint:gosec // G115: page bounds are validated
		Offset: int32(offset)}) //nolint:gosec // G115: page bounds are validated
	if err != nil {
		return nil, 0, fmt.Errorf("cityservices: admin reports: %w", err)
	}
	return mapRows(rows, fromAdminReport), int(total), nil
}

// AdminReportByID is one report.
func (s *Store) AdminReportByID(ctx context.Context, id uint64) (AdminReport, error) {
	r, err := s.q.AdminReport(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminReport{}, ErrNotFound
	}
	return fromAdminReport(adminReportRow(r)), err
}

// CloseReport resolves or dismisses an open report; ErrMoved when it is no longer open.
func (s *Store) CloseReport(ctx context.Context, id uint64, to string, now time.Time) error {
	n, err := s.q.CloseReport(ctx, store.CloseReportParams{Status: to, Now: at(now), ID: id})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrMoved
	}
	return nil
}

// ---------------------------------------------------------------------------
// Applications → listing

// Approval is what the team decides on top of the application when publishing it.
type Approval struct {
	CategoryID uint64
	Phone      sql.NullString // the venue's public phone (never copied from the applicant's contact phone)
	Note       sql.NullString
	// Photos turns the application's photo file ids into the listing's public ones inside the approve transaction
	// (the private pending photos are promoted, decision 2026-10-12); nil keeps the ids as they are.
	Photos func(ctx context.Context, tx *sql.Tx, owner uint64, ids []uint64) ([]uint64, error)
}

func offerInput(o join.Offer, i int) ServiceInput {
	n := func(p *int64) sql.NullInt64 {
		if p == nil {
			return sql.NullInt64{}
		}
		return sql.NullInt64{Int64: *p, Valid: true}
	}
	sp := func(p *string) sql.NullString {
		if p == nil || *p == "" {
			return sql.NullString{}
		}
		return sql.NullString{String: *p, Valid: true}
	}
	kind := o.Kind
	if kind == "" {
		kind = "session"
	}
	return ServiceInput{Kind: kind, Name: o.Name, Description: sp(o.Description), Format: sp(o.Format),
		DurationMinutes: n(o.DurationMinutes), AgeMinMonths: n(o.AgeMinMonths), AgeMaxMonths: n(o.AgeMaxMonths),
		Capacity: n(o.Capacity), PriceToman: n(o.PriceToman), PackageSessions: n(o.PackageSessions),
		PackageValidityDays: n(o.PackageValidityDays), SortOrder: int32(i), IsActive: true} //nolint:gosec // G115: ≤ join.MaxServices
}

// ApproveApplication publishes a submitted / in-review application as a listing in one transaction: the row is locked,
// a new published + verified listing is created (or the one it already points at is updated, its old services
// deactivated) with the place, photos, weekly hours and services of the application, and the application moves to
// approved. The photos go through in.Photos first (pending → public); the application keeps the resulting ids.
// ErrMoved when it is no longer approvable. Returns the listing id.
func (s *Store) ApproveApplication(ctx context.Context, id uint64, in Approval, now time.Time) (uint64, error) {
	var listingID uint64
	err := s.inTx(ctx, func(tx *sql.Tx, cq *store.Queries) error {
		q := joinstore.New(tx)
		row, err := q.AdminLockApplication(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("cityservices: lock application: %w", err)
		}
		if !join.CanApprove(row.Status) {
			return ErrMoved
		}
		a := join.Decode(row)
		mode := row.BookingMode.String
		if mode == "" {
			mode = ModeRequest
		}
		photos := a.Draft.PhotoIDs
		if in.Photos != nil && len(photos) > 0 {
			if photos, err = in.Photos(ctx, tx, row.UserID, photos); err != nil {
				return err
			}
			if err := q.SetApplicationPhotos(ctx, joinstore.SetApplicationPhotosParams{PhotoFileIds: jsonList(photos),
				UpdatedAt: sql.NullTime{Time: now, Valid: true}, ID: id, UserID: row.UserID}); err != nil {
				return fmt.Errorf("cityservices: application photos: %w", err)
			}
		}
		owner := validID(row.UserID)
		if row.ListingID.Valid {
			listingID = uint64(row.ListingID.Int64) //nolint:gosec // G115: ids are positive
			if err := cq.PublishApplicationUpdate(ctx, store.PublishApplicationUpdateParams{CategoryID: in.CategoryID,
				CityID: a.Draft.CityID, Name: row.BusinessName.String, District: row.District, Address: row.Address,
				Phone: in.Phone, BookingMode: mode, Lat: row.Lat, Lng: row.Lng, About: row.About, AgeRanges: row.AgeRanges,
				Amenities: row.Amenities, WeeklyHours: row.WeeklyHours, PhotoFileIds: jsonList(photos), VerifiedAt: at(now),
				OwnerUserID: owner, UpdatedAt: at(now), ID: listingID}); err != nil {
				return fmt.Errorf("cityservices: update listing: %w", err)
			}
			if err := cq.DeactivateListingServices(ctx, store.DeactivateListingServicesParams{UpdatedAt: at(now),
				ListingID: listingID}); err != nil {
				return err
			}
		} else {
			n, err := cq.PublishApplicationInsert(ctx, store.PublishApplicationInsertParams{CategoryID: in.CategoryID,
				CityID: a.Draft.CityID, Name: row.BusinessName.String, District: row.District, Address: row.Address,
				Phone: in.Phone, BookingMode: mode, Lat: row.Lat, Lng: row.Lng, About: row.About, AgeRanges: row.AgeRanges,
				Amenities: row.Amenities, WeeklyHours: row.WeeklyHours, PhotoFileIds: jsonList(photos), VerifiedAt: at(now),
				OwnerUserID: owner, CreatedAt: at(now), UpdatedAt: at(now)})
			if err != nil {
				return fmt.Errorf("cityservices: insert listing: %w", err)
			}
			listingID = uint64(n) //nolint:gosec // G115: auto-increment ids are positive
		}
		for i, o := range a.Draft.Services {
			if _, err := insertService(ctx, cq, listingID, offerInput(o, i), now); err != nil {
				return err
			}
		}
		n, err := q.AdminApproveApplication(ctx, joinstore.AdminApproveApplicationParams{
			ListingID:  sql.NullInt64{Int64: int64(listingID), Valid: true}, //nolint:gosec // G115: ids are positive
			ReviewNote: in.Note, ReviewedAt: sql.NullTime{Time: now, Valid: true}, UpdatedAt: sql.NullTime{Time: now, Valid: true},
			ID: id, Status: row.Status})
		if err != nil {
			return fmt.Errorf("cityservices: approve: %w", err)
		}
		if n == 0 {
			return ErrMoved
		}
		return nil
	})
	return listingID, err
}

// CategoryIDBySlug resolves a category slug (0 when unknown).
func (s *Store) CategoryIDBySlug(ctx context.Context, slug string) (uint64, error) {
	id, err := s.q.CategoryIDBySlug(ctx, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// ReviewedApplication is what ReviewApplication changed: the owner and, on a rejection, the photo file ids it
// detached (read from the locked row, so a concurrent edit cannot slip a photo past the delete).
type ReviewedApplication struct {
	UserID   uint64
	PhotoIDs []uint64
}

// ReviewApplication moves an application to in_review / needs_info / rejected in one transaction: the row is locked,
// the move re-checked against its current status (ErrMoved when no longer allowed) and, on a rejection, the photo ids
// cleared from the row. An in_review move without a note keeps the current note. The caller deletes the returned
// photo files after the commit.
func (s *Store) ReviewApplication(ctx context.Context, id uint64, to string, note sql.NullString, now time.Time) (ReviewedApplication, error) {
	var out ReviewedApplication
	err := s.inTx(ctx, func(tx *sql.Tx, _ *store.Queries) error {
		q := joinstore.New(tx)
		row, err := q.AdminLockApplication(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("cityservices: lock application: %w", err)
		}
		if !join.CanReview(row.Status, to) {
			return ErrMoved
		}
		if to == join.StatusInReview && !note.Valid {
			note = row.ReviewNote
		}
		at := sql.NullTime{Time: now, Valid: true}
		n, err := q.AdminReviewApplication(ctx, joinstore.AdminReviewApplicationParams{Status: to, ReviewNote: note,
			ReviewedAt: at, UpdatedAt: at, ID: id, Status_2: row.Status})
		if err != nil {
			return fmt.Errorf("cityservices: review: %w", err)
		}
		if n == 0 {
			return ErrMoved
		}
		out.UserID = row.UserID
		if to == join.StatusRejected {
			if out.PhotoIDs = join.Decode(row).Draft.PhotoIDs; len(out.PhotoIDs) > 0 {
				if err := q.AdminClearApplicationPhotos(ctx, joinstore.AdminClearApplicationPhotosParams{UpdatedAt: at, ID: id}); err != nil {
					return fmt.Errorf("cityservices: clear photos: %w", err)
				}
			}
		}
		return nil
	})
	return out, err
}
