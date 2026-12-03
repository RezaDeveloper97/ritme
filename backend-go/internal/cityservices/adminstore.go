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
)

// ErrInUse is a delete refused because rows still depend on the row.
var ErrInUse = errors.New("cityservices: in use")

// Admin-side reads and writes (sqlc queries, db/queries/cityservices/admin.sql).

// Table names of the two taxonomies (a closed set: never user input). Each has its own named queries.
const (
	TableCities     = "city_service_cities"
	TableCategories = "city_service_categories"
)

// TaxonInput is the writable part of a city / category.
type TaxonInput struct {
	Slug      string
	Name      json.RawMessage
	Icon      sql.NullString // categories only
	SortOrder int32
	IsActive  bool
}

// AdminTaxa lists every city or category with its listing count.
func (s *Store) AdminTaxa(ctx context.Context, table string) ([]Taxon, error) {
	if table == TableCategories {
		rows, err := s.q.AdminCategories(ctx)
		if err != nil {
			return nil, fmt.Errorf("cityservices: taxa: %w", err)
		}
		return mapRows(rows, categoryTaxon), nil
	}
	rows, err := s.q.AdminCities(ctx)
	if err != nil {
		return nil, fmt.Errorf("cityservices: taxa: %w", err)
	}
	return mapRows(rows, cityTaxon), nil
}

func categoryTaxon(r store.AdminCategoriesRow) Taxon {
	return Taxon{ID: r.ID, Slug: r.Slug, Name: json.RawMessage(r.Name), Icon: r.Icon, SortOrder: int(r.SortOrder),
		IsActive: r.IsActive, Listings: r.Listings}
}

func cityTaxon(r store.AdminCitiesRow) Taxon {
	return Taxon{ID: r.ID, Slug: r.Slug, Name: json.RawMessage(r.Name), SortOrder: int(r.SortOrder), IsActive: r.IsActive,
		Listings: r.Listings}
}

// AdminTaxon is one city / category by id.
func (s *Store) AdminTaxon(ctx context.Context, table string, id uint64) (Taxon, error) {
	var t Taxon
	var err error
	if table == TableCategories {
		var r store.AdminCategoryRow
		r, err = s.q.AdminCategory(ctx, id)
		t = categoryTaxon(store.AdminCategoriesRow(r))
	} else {
		var r store.AdminCityRow
		r, err = s.q.AdminCity(ctx, id)
		t = cityTaxon(store.AdminCitiesRow(r))
	}
	if errors.Is(err, sql.ErrNoRows) {
		return Taxon{}, ErrNotFound
	}
	if err != nil {
		return Taxon{}, fmt.Errorf("cityservices: taxa: %w", err)
	}
	return t, nil
}

// SlugTaken reports whether another row of table uses slug.
func (s *Store) SlugTaken(ctx context.Context, table, slug string, exceptID uint64) (bool, error) {
	var n int64
	var err error
	if table == TableCategories {
		n, err = s.q.CategorySlugCount(ctx, store.CategorySlugCountParams{Slug: slug, ExceptID: exceptID})
	} else {
		n, err = s.q.CitySlugCount(ctx, store.CitySlugCountParams{Slug: slug, ExceptID: exceptID})
	}
	return n > 0, err
}

// SaveTaxon inserts (id 0) or updates a city / category and returns its id.
func (s *Store) SaveTaxon(ctx context.Context, table string, id uint64, in TaxonInput, now time.Time) (uint64, error) {
	if id == 0 {
		var n int64
		var err error
		if table == TableCategories {
			n, err = s.q.InsertCategory(ctx, store.InsertCategoryParams{Slug: in.Slug, Name: string(in.Name), Icon: in.Icon,
				SortOrder: in.SortOrder, IsActive: in.IsActive, CreatedAt: at(now), UpdatedAt: at(now)})
		} else {
			n, err = s.q.InsertCity(ctx, store.InsertCityParams{Slug: in.Slug, Name: string(in.Name), SortOrder: in.SortOrder,
				IsActive: in.IsActive, CreatedAt: at(now), UpdatedAt: at(now)})
		}
		if err != nil {
			return 0, err
		}
		return uint64(n), nil //nolint:gosec // G115: auto-increment ids are positive
	}
	var err error
	if table == TableCategories {
		err = s.q.UpdateCategory(ctx, store.UpdateCategoryParams{Slug: in.Slug, Name: string(in.Name), Icon: in.Icon,
			SortOrder: in.SortOrder, IsActive: in.IsActive, UpdatedAt: at(now), ID: id})
	} else {
		err = s.q.UpdateCity(ctx, store.UpdateCityParams{Slug: in.Slug, Name: string(in.Name), SortOrder: in.SortOrder,
			IsActive: in.IsActive, UpdatedAt: at(now), ID: id})
	}
	return id, err
}

// DeleteTaxon removes a city / category; ErrInUse while listings use it.
func (s *Store) DeleteTaxon(ctx context.Context, table string, id uint64) error {
	t, err := s.AdminTaxon(ctx, table, id)
	if err != nil {
		return err
	}
	if t.Listings > 0 {
		return ErrInUse
	}
	if table == TableCategories {
		return s.q.DeleteCategory(ctx, id)
	}
	return s.q.DeleteCity(ctx, id)
}

// TaxonExists reports whether a city / category row exists.
func (s *Store) TaxonExists(ctx context.Context, table string, id uint64) (bool, error) {
	var n int64
	var err error
	if table == TableCategories {
		n, err = s.q.CategoryCount(ctx, id)
	} else {
		n, err = s.q.CityCount(ctx, id)
	}
	return n > 0, err
}

// ListingInput is the writable part of a listing (photos are managed by their own endpoints).
type ListingInput struct {
	CategoryID, CityID                                      uint64
	Name                                                    string
	District, Address, Phone, Description, PriceText, Hours sql.NullString
	BookingMode                                             string
	BookingURL                                              sql.NullString
	SortOrder                                               int32
	IsActive                                                bool
}

// AdminListingFilter filters the admin listing list.
type AdminListingFilter struct {
	CityID, CategoryID uint64
	Status             string // all | active | inactive
	Query              string
	ListingStatus      string // CB-DIR-05: "" = any, else one of ListingStatuses (draft | pending | published | suspended)
}

// AdminListings is one page of listings (any state) and the total.
func (s *Store) AdminListings(ctx context.Context, f AdminListingFilter, limit, offset int) ([]Listing, int, error) {
	c := store.CountAdminListingsParams{CityID: f.CityID, CategoryID: f.CategoryID, Active: f.Status,
		ListingStatus: f.ListingStatus} // CB-DIR-05: listing status
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
		c.QLike, c.QLikeText = like, sql.NullString{String: like, Valid: true}
	}
	total, err := s.q.CountAdminListings(ctx, c)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.q.AdminListings(ctx, store.AdminListingsParams{CityID: c.CityID, CategoryID: c.CategoryID,
		Active: c.Active, ListingStatus: c.ListingStatus, QLike: c.QLike, QLikeText: c.QLikeText,
		Limit: int32(limit), Offset: int32(offset)}) //nolint:gosec // G115: page bounds are validated
	if err != nil {
		return nil, 0, err
	}
	return mapRows(rows, func(r store.AdminListingsRow) Listing { return fromListing(listingRow(r)) }), int(total), nil
}

// AdminListing is one listing in any state.
func (s *Store) AdminListing(ctx context.Context, id uint64) (Listing, error) {
	r, err := s.q.AdminListing(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Listing{}, ErrNotFound
	}
	if err != nil {
		return Listing{}, err
	}
	return fromListing(r), nil
}

// SaveListing inserts (id 0) or updates a listing and returns its id.
func (s *Store) SaveListing(ctx context.Context, id uint64, in ListingInput, now time.Time) (uint64, error) {
	if id == 0 {
		n, err := s.q.InsertListing(ctx, store.InsertListingParams{CategoryID: in.CategoryID, CityID: in.CityID,
			Name: in.Name, District: in.District, Address: in.Address, Phone: in.Phone, Description: in.Description,
			PriceText: in.PriceText, HoursText: in.Hours, BookingMode: in.BookingMode, BookingUrl: in.BookingURL,
			SortOrder: in.SortOrder, IsActive: in.IsActive, CreatedAt: at(now), UpdatedAt: at(now)})
		if err != nil {
			return 0, err
		}
		return uint64(n), nil //nolint:gosec // G115: auto-increment ids are positive
	}
	err := s.q.UpdateListing(ctx, store.UpdateListingParams{CategoryID: in.CategoryID, CityID: in.CityID, Name: in.Name,
		District: in.District, Address: in.Address, Phone: in.Phone, Description: in.Description,
		PriceText: in.PriceText, HoursText: in.Hours, BookingMode: in.BookingMode, BookingUrl: in.BookingURL,
		SortOrder: in.SortOrder, IsActive: in.IsActive, UpdatedAt: at(now), ID: id})
	return id, err
}

// SetPhotos replaces a listing's photo path list.
func (s *Store) SetPhotos(ctx context.Context, id uint64, photos []string, now time.Time) error {
	b, err := json.Marshal(photos)
	if err != nil {
		return err
	}
	return s.q.SetListingPhotos(ctx, store.SetListingPhotosParams{Photos: sql.NullString{String: string(b), Valid: true},
		UpdatedAt: at(now), ID: id})
}

// ToggleListing flips is_active.
func (s *Store) ToggleListing(ctx context.Context, id uint64, now time.Time) error {
	return s.q.ToggleListing(ctx, store.ToggleListingParams{UpdatedAt: at(now), ID: id})
}

// DeleteListing removes a listing; ErrInUse while booking requests reference it (deactivate it instead).
func (s *Store) DeleteListing(ctx context.Context, id uint64) error {
	n, err := s.q.CountListingBookings(ctx, id)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrInUse
	}
	return s.q.DeleteListing(ctx, id)
}

// AdminBookingFilter filters the request queue.
type AdminBookingFilter struct {
	Status    string // "" = all
	ListingID uint64
}

// AdminBookings is one page of the queue (oldest open first, then newest) and the total.
func (s *Store) AdminBookings(ctx context.Context, f AdminBookingFilter, limit, offset int) ([]Booking, int, error) {
	total, err := s.q.CountAdminBookings(ctx, store.CountAdminBookingsParams{Status: f.Status, ListingID: f.ListingID})
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.q.AdminBookings(ctx, store.AdminBookingsParams{Status: f.Status, ListingID: f.ListingID,
		Limit: int32(limit), Offset: int32(offset)}) //nolint:gosec // G115: page bounds are validated
	if err != nil {
		return nil, 0, fmt.Errorf("cityservices: bookings: %w", err)
	}
	return mapRows(rows, func(r store.AdminBookingsRow) Booking { return fromBooking(bookingRow(r)) }), int(total), nil
}

// AdminBooking is one request.
func (s *Store) AdminBooking(ctx context.Context, id uint64) (Booking, error) {
	r, err := s.q.AdminBooking(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Booking{}, ErrNotFound
	}
	if err != nil {
		return Booking{}, err
	}
	return fromBooking(r), nil
}

// MoveBooking sets a request's status (compare-and-set on `from`) and the note shown to the user.
func (s *Store) MoveBooking(ctx context.Context, id uint64, from, to string, note sql.NullString, now time.Time) (bool, error) {
	// CB-DIR-03: the move also stamps the status history (confirmed_at / cancelled_at + cancelled_by / completed_at)
	// and a rejected or cancelled booking gives its slot seat back, in one transaction with the status change.
	done := false
	err := s.inTx(ctx, func(_ *sql.Tx, q *store.Queries) error {
		n, err := q.MoveBooking(ctx, store.MoveBookingParams{ToStatus: to, StatusNote: note, Now: at(now), MovedTo: to,
			StampAt: now, CancelledBy: CancelledByAdmin, ID: id, FromStatus: from})
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		done = true
		if to != StatusRejected && to != StatusCancelled {
			return nil
		}
		slot, err := q.BookingSlotID(ctx, id)
		if err != nil {
			return err
		}
		return releaseSeat(ctx, q, slot, now)
	})
	return done, err
}
