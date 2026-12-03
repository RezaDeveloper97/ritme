// Package cityservices is the city-services directory of bloom B-N10-05 (D-92, docs/night-bloom/extras.md §4):
// classes, pools and playhouses near the user, plus simple booking requests. Go only, no Laravel counterpart.
//
//   - Admin content: cities, categories (class / pool / playhouse, editable) and listings (name, district, address,
//     phone, description, price and hours text, photos on the public disk, booking mode link | request | phone,
//     booking URL). Admin API under /api/admin/v1/city-services/* (capability content) and the request queue under
//     /api/admin/v1/city-service-bookings/* (capability support: the queue holds contact details).
//   - User API /api/v1/city-services/*: options, listing list (city + category filter) and detail, a booking REQUEST
//     for a `request`-mode listing and «رزروها» — the user's own requests with a user-visible status, cancel.
//
// Privacy (extras.md §4): a booking carries contact name + phone, a preferred day, an optional child AGE RANGE and a
// short note — never a health or medical field, never cycle / pregnancy state, never an account id toward a venue.
// BookingNotifier (notifier.go) is the only door to a venue and is typed with exactly those allow-listed fields; its
// `fake` implementation logs ids only. Listings and bookings live in their own tables and join no health table.
//
// Thin on purpose: CB-DIR-01 extends the listing table (map, services, slots, reviews) and CB-DIR-09 replaces the
// simple bookings list; both keep these rows rendering.
package cityservices

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ritme/backend-go/internal/cityservices/store"
	"github.com/ritme/backend-go/internal/platform/civildate"
	"github.com/ritme/backend-go/internal/platform/jsonx"
)

// Booking modes of a listing.
const (
	ModeLink    = "link"    // book on the venue's own page (booking_url)
	ModeRequest = "request" // a request lands in the admin queue
	ModePhone   = "phone"   // call the venue
)

// Modes lists the valid booking modes.
var Modes = []string{ModeLink, ModeRequest, ModePhone}

// Booking statuses.
const (
	StatusRequested = "requested"
	StatusConfirmed = "confirmed"
	StatusRejected  = "rejected"
	StatusCancelled = "cancelled"
	StatusCompleted = "completed"
)

// Statuses lists the valid booking statuses.
var Statuses = []string{StatusRequested, StatusConfirmed, StatusRejected, StatusCancelled, StatusCompleted}

// transitions is the status machine (the admin team moves requests; the owner may only cancel).
var transitions = map[string][]string{
	StatusRequested: {StatusConfirmed, StatusRejected, StatusCancelled},
	StatusConfirmed: {StatusCompleted, StatusCancelled},
}

// CanMove reports whether a booking may go from one status to another.
func CanMove(from, to string) bool {
	for _, s := range transitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

// AgeRanges are the child age ranges a request may carry (the only child detail that is ever sent).
var AgeRanges = []string{"0-1", "1-3", "3-6", "6-12", "12+"}

// Limits.
const (
	MaxPhotos        = 8
	MaxOpenBookings  = 10 // open requests (requested | confirmed, not past) per user
	MaxAdvanceDays   = 365
	PhotoDir         = "city-services"
	DefaultPerPage   = 20
	MaxPerPage       = 50
	maxBookingsShown = 100
)

// Store reads and writes the city-services tables through the sqlc queries of db/queries/cityservices (rows.go maps
// the generated rows onto the types below).
type Store struct {
	db *sql.DB
	q  *store.Queries
}

// NewStore wires the store.
func NewStore(db *sql.DB) *Store { return &Store{db: db, q: store.New(db)} }

// ErrNotFound is a missing (or not visible) row.
var ErrNotFound = errors.New("cityservices: not found")

// ---------------------------------------------------------------------------
// Rows

// Taxon is a city or a category.
type Taxon struct {
	ID        uint64
	Slug      string
	Name      json.RawMessage
	Icon      sql.NullString
	SortOrder int
	IsActive  bool
	Listings  int64
}

// Listing is one venue joined with its city and category.
type Listing struct {
	ID          uint64
	CategoryID  uint64
	CityID      uint64
	Name        string
	District    sql.NullString
	Address     sql.NullString
	Phone       sql.NullString
	Description sql.NullString
	PriceText   sql.NullString
	HoursText   sql.NullString
	Photos      []string
	BookingMode string
	BookingURL  sql.NullString
	SortOrder   int
	IsActive    bool
	CreatedAt   sql.NullTime
	UpdatedAt   sql.NullTime
	CatSlug     string
	CatName     json.RawMessage
	CatIcon     sql.NullString
	CityName    json.RawMessage
	CitySlug    string
	Dir         // CB-DIR-01 directory columns (directory.go), additive
}

// Booking is one booking request joined with its listing.
type Booking struct {
	ID            uint64
	UserID        uint64
	ListingID     uint64
	ContactName   string
	ContactPhone  string
	PreferredDate civildate.Date
	ChildAgeRange sql.NullString
	Note          sql.NullString
	Status        string
	StatusNote    sql.NullString
	CreatedAt     sql.NullTime
	UpdatedAt     sql.NullTime
	Listing       Listing
	BookingDir    // CB-DIR-03: code, service, slot, child, status history, review (booking.go), additive
}

// ---------------------------------------------------------------------------
// Public reads

// ActiveTaxa returns the active cities and categories that have a visible (active + published, CB-DIR-02) listing.
// CB-DIR-02: a category with no visible listing is hidden too (bloom listed every active category).
//
// CB-DIR-13: allCities (`?scope=join`, the business application) returns every active city instead — the first business
// in a new city would otherwise have no city chip to pick (a city only shows up once it has a published listing).
func (s *Store) ActiveTaxa(ctx context.Context, allCities bool) (cities, categories []Taxon, err error) {
	var rows []store.PublicCitiesRow
	if allCities {
		var all []store.ActiveCitiesRow
		all, err = s.q.ActiveCities(ctx)
		for _, r := range all {
			rows = append(rows, store.PublicCitiesRow(r))
		}
	} else {
		rows, err = s.q.PublicCities(ctx)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("cityservices: taxa: %w", err)
	}
	cities = mapRows(rows, func(r store.PublicCitiesRow) Taxon {
		return Taxon{ID: r.ID, Slug: r.Slug, Name: json.RawMessage(r.Name), SortOrder: int(r.SortOrder), IsActive: r.IsActive}
	})
	cats, err := s.q.PublicCategories(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("cityservices: taxa: %w", err)
	}
	categories = mapRows(cats, func(r store.PublicCategoriesRow) Taxon {
		return Taxon{ID: r.ID, Slug: r.Slug, Name: json.RawMessage(r.Name), Icon: r.Icon, SortOrder: int(r.SortOrder),
			IsActive: r.IsActive}
	})
	return cities, categories, nil
}

// ListFilter filters the public listing list.
type ListFilter struct {
	CityID   uint64
	Category string // slug
}

// PublicListing is one active listing (ErrNotFound otherwise, also when its city or category is inactive).
func (s *Store) PublicListing(ctx context.Context, id uint64) (Listing, error) {
	r, err := s.q.PublicListing(ctx, id) // CB-DIR-02: + status = published
	if errors.Is(err, sql.ErrNoRows) {
		return Listing{}, ErrNotFound
	}
	if err != nil {
		return Listing{}, err
	}
	return fromListing(listingRow(r)), nil
}

// HasActive reports whether at least one listing is visible to users (the «برای مادر و کودک» tile switch).
func (s *Store) HasActive(ctx context.Context) (bool, error) {
	n, err := s.q.HasActiveListing(ctx)
	return n > 0, err
}

// ---------------------------------------------------------------------------
// Bookings

// NewBooking is a validated request.
type NewBooking struct {
	ListingID     uint64
	ContactName   string
	ContactPhone  string
	PreferredDate civildate.Date
	ChildAgeRange sql.NullString
	Note          sql.NullString
}

// UserBookings lists the user's own bookings, newest first.
func (s *Store) UserBookings(ctx context.Context, userID uint64) ([]Booking, error) {
	rows, err := s.q.UserBookings(ctx, store.UserBookingsParams{UserID: userID, Limit: maxBookingsShown})
	if err != nil {
		return nil, fmt.Errorf("cityservices: bookings: %w", err)
	}
	return mapRows(rows, func(r store.UserBookingsRow) Booking { return fromBooking(bookingRow(r)) }), nil
}

// UserBooking is one booking of the user (ErrNotFound for anyone else's: owner-only).
func (s *Store) UserBooking(ctx context.Context, userID, id uint64) (Booking, error) {
	r, err := s.q.UserBooking(ctx, store.UserBookingParams{ID: id, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return Booking{}, ErrNotFound
	}
	if err != nil {
		return Booking{}, err
	}
	return fromBooking(bookingRow(r)), nil
}

// ---------------------------------------------------------------------------
// JSON

// pick returns the translation of a {"fa": …, "en": …} column for locale (default language, then any).
func pick(raw json.RawMessage, locale, def string) string {
	var m map[string]string
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	for _, k := range []string{locale, def} {
		if v := strings.TrimSpace(m[k]); v != "" {
			return v
		}
	}
	for _, v := range m {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func nullStr(s sql.NullString) any {
	if !s.Valid || s.String == "" {
		return nil
	}
	return s.String
}

// Labeler resolves translatable columns and photo URLs for one request.
type Labeler struct {
	Locale  string
	Default string
	AppURL  string
	URL     func(appURL, path string) string
	Now     time.Time // CB-DIR-03: the request time (cancel / reschedule flags); zero = time.Now()
}

func (l Labeler) name(raw json.RawMessage) string { return pick(raw, l.Locale, l.Default) }

func (l Labeler) photos(ps []string) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, l.URL(l.AppURL, p))
	}
	return out
}

// TaxonJSON is a city or category for the user API.
func (l Labeler) TaxonJSON(t Taxon, withIcon bool) *jsonx.OrderedMap {
	o := jsonx.Obj("id", t.ID, "slug", t.Slug, "name", l.name(t.Name))
	if withIcon {
		o.Set("icon", nullStr(t.Icon))
	}
	return o
}

func (l Labeler) place(x Listing) (cat, city *jsonx.OrderedMap) {
	cat = jsonx.Obj("slug", x.CatSlug, "name", l.name(x.CatName), "icon", nullStr(x.CatIcon))
	city = jsonx.Obj("id", x.CityID, "slug", x.CitySlug, "name", l.name(x.CityName))
	return cat, city
}

// CardJSON is a listing in the list. CB-DIR-02 appends the directory fields after bloom's (shape kept): coordinates,
// distance, verified badge, rating, age ranges, amenities, «از … تومان», open-now, next free slot and age fit; the
// photo prefers the structured place photos over bloom's public-disk ones.
func (l Labeler) CardJSON(x Listing, ci CardInfo) *jsonx.OrderedMap {
	cat, city := l.place(x)
	o := jsonx.Obj("id", x.ID, "name", x.Name, "category", cat, "city", city, "district", nullStr(x.District),
		"price_text", nullStr(x.PriceText), "booking_mode", x.BookingMode, "photo_url", firstOrNil(l.listingPhotos(x)))
	l.directoryCard(o, x, ci)
	return o
}

// DetailJSON is the listing detail. booking_url is only present in `link` mode. CB-DIR-02 appends the place page
// (about, weekly hours, rules, cancel policy, services, next slots, reviews summary).
func (l Labeler) DetailJSON(x Listing, ci CardInfo, d PlaceDetail) *jsonx.OrderedMap {
	o := l.CardJSON(x, ci)
	o.Set("address", nullStr(x.Address))
	o.Set("phone", nullStr(x.Phone))
	o.Set("description", nullStr(x.Description))
	o.Set("hours_text", nullStr(x.HoursText))
	o.Set("photos", l.listingPhotos(x))
	var link any
	if x.BookingMode == ModeLink {
		link = nullStr(x.BookingURL)
	}
	o.Set("booking_url", link)
	l.directoryDetail(o, x, d)
	return o
}

// BookingJSON is a booking for its owner. CB-DIR-03 appends the directory fields after bloom's (shape kept) and
// refines can_cancel with the slot and the place's cancel window (booking_json.go).
func (l Labeler) BookingJSON(b Booking) *jsonx.OrderedMap {
	cat, city := l.place(b.Listing)
	now := l.now()
	o := jsonx.Obj(
		"id", b.ID,
		"status", b.Status,
		"status_note", nullStr(b.StatusNote),
		"preferred_date", b.PreferredDate.String(),
		"child_age_range", nullStr(b.ChildAgeRange),
		"note", nullStr(b.Note),
		"contact_name", b.ContactName,
		"contact_phone", b.ContactPhone,
		"can_cancel", b.CancelStateAt(now) == CancelAllowed,
		"created_at", timeJSON(b.CreatedAt),
		"listing", jsonx.Obj("id", b.Listing.ID, "name", b.Listing.Name, "category", cat, "city", city,
			"district", nullStr(b.Listing.District), "address", nullStr(b.Listing.Address),
			"phone", nullStr(b.Listing.Phone), "photo_url", firstOrNil(l.photos(b.Listing.Photos))),
	)
	l.directoryBooking(o, b, now)
	return o
}

func firstOrNil(ps []string) any {
	if len(ps) == 0 {
		return nil
	}
	return ps[0]
}

func timeJSON(t sql.NullTime) any {
	if !t.Valid {
		return nil
	}
	return t.Time.In(civildate.Tehran).Format("2006-01-02T15:04:05-07:00")
}
