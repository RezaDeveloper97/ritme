package cityservices

// Conversions between the sqlc rows (internal/cityservices/store, db/queries/cityservices/*.sql) and the package's own
// row types. The listing / booking queries all select one column list, so their generated row types are identical and
// convert into listingRow / bookingRow with a plain Go conversion.
//
// Width notes: sqlc types the parameters by column (SMALLINT → int16, INT → int32, unsigned → uint); every value the
// package writes is bounded by its validation rules (minutes ≤ 600, months ≤ 240, capacity ≤ MaxSlotCapacity,
// sessions ≤ 200, validity ≤ 730 days, cancel hours ≤ 720, scores ≤ 5, price ≤ join.MaxPrice), so the narrowing
// conversions below never wrap. DECIMAL coordinates and ratings travel as their exact text, parsed / formatted the way
// database/sql converts a float.

import (
	"database/sql"
	"encoding/json"
	"strconv"
	"time"

	"github.com/ritme/backend-go/internal/cityservices/store"
	"github.com/ritme/backend-go/internal/platform/civildate"
)

// listingRow is the shared column list of the listing reads (PublicListing, SearchListings, AdminListing(s)).
type listingRow = store.AdminListingRow

// bookingRow is the shared column list of the booking reads (UserBooking(s…), AdminBooking(s)).
type bookingRow = store.AdminBookingRow

// serviceRow is the shared column list of ActiveServices / ActiveServiceRow.
type serviceRow = store.ActiveServicesRow

// slotRow is the shared column list of OpenSlots / BookableSlot.
type slotRow = store.OpenSlotsRow

// adminServiceRow / adminSlotRow / adminReviewRow / adminReportRow: the shared lists of the admin list + by-id reads.
type (
	adminServiceRow = store.AdminServicesRow
	adminSlotRow    = store.AdminSlotsRow
	adminReviewRow  = store.AdminReviewsRow
	adminReportRow  = store.AdminReportsRow
)

func fromListing(r listingRow) Listing {
	l := Listing{ID: r.ID, CategoryID: r.CategoryID, CityID: r.CityID, Name: r.Name, District: r.District,
		Address: r.Address, Phone: r.Phone, Description: r.Description, PriceText: r.PriceText, HoursText: r.HoursText,
		BookingMode: r.BookingMode, BookingURL: r.BookingUrl, SortOrder: int(r.SortOrder), IsActive: r.IsActive,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, CatSlug: r.CatSlug, CatName: json.RawMessage(r.CatName),
		CatIcon: r.CatIcon, CityName: json.RawMessage(r.CityName), CitySlug: r.CitySlug}
	l.Photos = decodePhotos(r.Photos)
	l.Dir = Dir{Status: r.Status, Verified: r.VerifiedAt.Valid, Lat: decFloat(r.Lat), Lng: decFloat(r.Lng),
		About: r.About, WebsiteURL: r.WebsiteUrl, CancelFreeHours: n16(r.CancelFreeHours), CancelPolicy: r.CancelPolicy,
		Rules: r.Rules, RatingAvg: decFloat(r.RatingAvg), RatingCount: int(r.RatingCount)}
	l.apply(dirScan{ages: r.AgeRanges, amenities: r.Amenities, hours: r.WeeklyHours, photos: r.PhotoFileIds})
	return l
}

// decodePhotos reads bloom's public-disk photo list (a malformed column reads as no photos).
func decodePhotos(n sql.NullString) []string {
	var out []string
	if n.Valid && n.String != "" {
		_ = json.Unmarshal([]byte(n.String), &out)
	}
	return out
}

func fromBooking(r bookingRow) Booking {
	b := Booking{ID: r.ID, UserID: r.UserID, ListingID: r.ListingID, ContactName: r.ContactName,
		ContactPhone: r.ContactPhone, PreferredDate: r.PreferredDate, ChildAgeRange: r.ChildAgeRange, Note: r.Note,
		Status: r.Status, StatusNote: r.StatusNote, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	b.Listing = Listing{ID: r.LID, CategoryID: r.LCategoryID, CityID: r.LCityID, Name: r.LName, District: r.LDistrict,
		Address: r.LAddress, Phone: r.LPhone, Description: r.LDescription, PriceText: r.LPriceText,
		HoursText: r.LHoursText, BookingMode: r.LBookingMode, BookingURL: r.LBookingUrl, SortOrder: int(r.LSortOrder),
		IsActive: r.LIsActive, CreatedAt: r.LCreatedAt, UpdatedAt: r.LUpdatedAt, CatSlug: r.CatSlug,
		CatName: json.RawMessage(r.CatName), CatIcon: r.CatIcon, CityName: json.RawMessage(r.CityName),
		CitySlug: r.CitySlug, Photos: decodePhotos(r.LPhotos)}
	b.BookingDir = BookingDir{Code: r.Code, ServiceID: r.ServiceID, SlotID: r.SlotID, ChildID: r.ChildID,
		PriceToman: n32(r.PriceToman), ConfirmedAt: r.ConfirmedAt, CancelledAt: r.CancelledAt, CancelledBy: r.CancelledBy,
		CompletedAt: r.CompletedAt, ServiceName: r.ServiceName, ServiceDuration: n16(r.ServiceDuration),
		SlotStartsAt: r.SlotStartsAt, SlotEndsAt: r.SlotEndsAt, ChildName: r.ChildName, ChildBirth: dateTime(r.ChildBirth),
		PlaceLat: decFloat(r.PlaceLat), PlaceLng: decFloat(r.PlaceLng), CancelFreeHours: n16(r.PlaceCancelFreeHours),
		CancelPolicy: r.PlaceCancelPolicy, ReviewID: r.ReviewID, ReviewRating: n16(r.ReviewRating),
		ReviewStatus: r.ReviewStatus}
	return b
}

func fromService(r serviceRow) Service {
	return Service{ID: r.ID, Kind: r.Kind, Name: r.Name, Description: r.Description, Format: r.Format,
		DurationMinutes: n16(r.DurationMinutes), AgeMinMonths: n16(r.AgeMinMonths), AgeMaxMonths: n16(r.AgeMaxMonths),
		Capacity: n16(r.Capacity), PriceToman: n32(r.PriceToman), PackageSessions: n16(r.PackageSessions),
		PackageValidityDays: n16(r.PackageValidityDays)}
}

func fromAdminService(r adminServiceRow) ServiceRow {
	return ServiceRow{Service: Service{ID: r.ID, Kind: r.Kind, Name: r.Name, Description: r.Description,
		Format: r.Format, DurationMinutes: n16(r.DurationMinutes), AgeMinMonths: n16(r.AgeMinMonths),
		AgeMaxMonths: n16(r.AgeMaxMonths), Capacity: n16(r.Capacity), PriceToman: n32(r.PriceToman),
		PackageSessions: n16(r.PackageSessions), PackageValidityDays: n16(r.PackageValidityDays)},
		SortOrder: int(r.SortOrder), IsActive: r.IsActive, Slots: int(r.SlotCount), Bookings: int(r.BookingCount)}
}

func fromSlot(r slotRow) Slot {
	return Slot{ID: r.ID, ServiceID: r.ServiceID, StartsAt: r.StartsAt, EndsAt: r.EndsAt, Capacity: int(r.Capacity),
		BookedCount: int(r.BookedCount)}
}

func fromAdminSlot(r adminSlotRow) SlotRow {
	return SlotRow{Slot: Slot{ID: r.ID, ServiceID: r.ServiceID, StartsAt: r.StartsAt, EndsAt: r.EndsAt,
		Capacity: int(r.Capacity), BookedCount: int(r.BookedCount)}, Status: r.Status}
}

func fromAdminReview(r adminReviewRow) AdminReview {
	return AdminReview{ID: r.ID, ListingID: r.ListingID, BookingID: r.BookingID, ListingName: r.ListingName,
		Rating: int(r.Rating), Cleanliness: n16(r.ScoreCleanliness), Instructor: n16(r.ScoreInstructor),
		Amenities: n16(r.ScoreAmenities), Body: r.Body, Status: r.Status, Author: firstName(r.Author),
		CreatedAt: r.CreatedAt}
}

func fromAdminReport(r adminReportRow) AdminReport {
	return AdminReport{ID: r.ID, ListingID: r.ListingID, ListingName: r.ListingName, Reason: r.Reason, Note: r.Note,
		Status: r.Status, ResolvedAt: r.ResolvedAt, CreatedAt: r.CreatedAt}
}

// mapRows converts a slice of generated rows.
func mapRows[R, T any](rows []R, f func(R) T) []T {
	out := make([]T, 0, len(rows))
	for _, r := range rows {
		out = append(out, f(r))
	}
	return out
}

// ---------------------------------------------------------------------------
// Scalar conversions

// decFloat reads a DECIMAL's text the way database/sql scans it into a float.
func decFloat(n sql.NullString) sql.NullFloat64 {
	var f sql.NullFloat64
	if n.Valid {
		_ = f.Scan(n.String) // DECIMAL text always parses
	}
	return f
}

// decText is a float written to a DECIMAL column (shortest text that round-trips).
func decText(f sql.NullFloat64) sql.NullString {
	if !f.Valid {
		return sql.NullString{}
	}
	return sql.NullString{String: strconv.FormatFloat(f.Float64, 'f', -1, 64), Valid: true}
}

// anyFloat / anyTime read an aggregate sqlc could not type (AVG, MIN of a DATETIME) like a direct Scan would.
func anyFloat(v any) (sql.NullFloat64, error) {
	var f sql.NullFloat64
	err := f.Scan(v)
	return f, err
}

func anyTime(v any) (time.Time, error) {
	var t time.Time
	var n sql.NullTime
	if err := n.Scan(v); err != nil {
		return t, err
	}
	return n.Time, nil
}

// dateTime is a DATE as the driver used to scan it: midnight, Tehran wall clock.
func dateTime(d civildate.NullDate) sql.NullTime {
	if !d.Valid {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: time.Date(d.Date.Year, d.Date.Month, d.Date.Day, 0, 0, 0, 0, civildate.Tehran), Valid: true}
}

func n16(n sql.NullInt16) sql.NullInt64 { return sql.NullInt64{Int64: int64(n.Int16), Valid: n.Valid} }
func n32(n sql.NullInt32) sql.NullInt64 { return sql.NullInt64{Int64: int64(n.Int32), Valid: n.Valid} }

func to16(n sql.NullInt64) sql.NullInt16 {
	return sql.NullInt16{Int16: int16(n.Int64), Valid: n.Valid} //nolint:gosec // G115: validated bounds (see top)
}

func to32(n sql.NullInt64) sql.NullInt32 {
	return sql.NullInt32{Int32: int32(n.Int64), Valid: n.Valid} //nolint:gosec // G115: validated bounds (see top)
}

func at(t time.Time) sql.NullTime { return sql.NullTime{Time: t, Valid: true} }

func validID(id uint64) sql.NullInt64 {
	return sql.NullInt64{Int64: int64(id), Valid: true} //nolint:gosec // G115: ids fit int64
}
