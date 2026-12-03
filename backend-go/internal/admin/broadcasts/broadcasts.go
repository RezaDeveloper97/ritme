// Package broadcasts is the admin «اعلان گروهی»: a notification for one mobile, a list of mobiles, a saved segment
// or every user (goose 00139; capability «messages»).
//
// A broadcast never talks to a push service. The queue job `admin.broadcast` writes one inbox row per recipient
// (user_notifications, type `announcement`) and the inbox sender (care.Pusher.TickNotices) pushes those rows by Web
// Push — so quiet hours, «متن خنثی», the retry rules and "one row is announced once" are the same for an admin
// broadcast as for every other notice, and a user without a subscription still finds it under the bell.
//
// Mobile numbers are matched and then dropped: the row keeps user ids only, and nothing here logs a number.
package broadcasts

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/admin/content/form"
	"github.com/ritme/backend-go/internal/admin/httpadmin"
	"github.com/ritme/backend-go/internal/admin/segments"
	"github.com/ritme/backend-go/internal/admin/store"
	"github.com/ritme/backend-go/internal/platform/jsonx"
	"github.com/ritme/backend-go/internal/platform/queue"
	"github.com/ritme/backend-go/internal/platform/validation"
	"github.com/ritme/backend-go/internal/platform/validation/phpval"
)

// Audiences.
const (
	AudienceAll     = "all"
	AudienceSegment = "segment"
	AudienceMobiles = "mobiles"
)

// Statuses of a broadcast.
const (
	StatusQueued  = "queued"
	StatusSending = "sending"
	StatusSent    = "sent"
	StatusFailed  = "failed"
)

const (
	// NoticeType is user_notifications.type of a broadcast's rows.
	NoticeType = "announcement"
	// MaxMobiles is how many numbers one broadcast to mobiles may name.
	MaxMobiles = 1000
	// Lengths that still fit a notification on a lock screen without being cut.
	maxTitle = "max:80"
	maxBody  = "max:240"
)

// Route is the registrar Routes takes (the admin core routes file's `h`).
type Route func(method, path string, chain httpadmin.Chain)

// Dispatcher enqueues the fan-out job (*queue.Queue).
type Dispatcher interface {
	DispatchWith(ctx context.Context, jobType string, payload any, opts ...queue.Option) error
}

// Handlers serve /broadcasts.
type Handlers struct {
	db     *sql.DB
	q      *store.Queries
	jobs   Dispatcher
	logger *slog.Logger
}

// New wires the handlers over db; jobs runs the fan-out (RegisterJobs on the same queue).
func New(db *sql.DB, jobs Dispatcher, logger *slog.Logger) *Handlers {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handlers{db: db, q: store.New(db), jobs: jobs, logger: logger}
}

// Routes mounts /broadcasts (capability «messages»: GET view, writes manage — httpadmin.RequirePermission).
func (h *Handlers) Routes(route Route, kit *httpadmin.Kit) {
	route(fiber.MethodGet, "/broadcasts", kit.Admin(h.List))
	route(fiber.MethodPost, "/broadcasts/preview", kit.Admin(h.Preview))
	route(fiber.MethodPost, "/broadcasts", kit.Admin(h.Store))
	route(fiber.MethodGet, "/broadcasts/:id", kit.Admin(h.Show))
}

// meta is admin_broadcasts.audience_meta.
type meta struct {
	SegmentID   uint64            `json:"segment_id,omitempty"`
	SegmentName string            `json:"segment_name,omitempty"`
	Filters     map[string]string `json:"filters,omitempty"`
	UserIDs     []uint64          `json:"user_ids,omitempty"`
	Requested   int               `json:"requested,omitempty"`
}

func broadcastJSON(b store.AdminBroadcast, adminName sql.NullString) *jsonx.OrderedMap {
	var m meta
	_ = json.Unmarshal(b.AudienceMeta, &m)
	var segment any
	if b.Audience == AudienceSegment {
		segment = jsonx.Obj("id", m.SegmentID, "name", m.SegmentName)
	}
	var requested any
	if b.Audience == AudienceMobiles {
		requested = m.Requested
	}
	var by any
	if b.CreatedBy.Valid {
		by = jsonx.Obj("id", b.CreatedBy.Int64, "name", httpadmin.NullString(adminName))
	}
	return jsonx.Obj(
		"id", b.ID,
		"title", form.Raw(b.Title),
		"body", form.NullRaw(b.Body),
		"action_url", httpadmin.NullString(b.ActionUrl),
		"audience", b.Audience,
		"segment", segment,
		"requested", requested,
		"status", b.Status,
		"recipients", b.Recipients,
		"created_by", by,
		"started_at", httpadmin.Time(b.StartedAt),
		"finished_at", httpadmin.Time(b.FinishedAt),
		"created_at", httpadmin.Time(b.CreatedAt),
	)
}

// List is GET /broadcasts: newest first.
func (h *Handlers) List(c fiber.Ctx) error {
	total, err := h.q.CountAdminBroadcasts(c.Context())
	if err != nil {
		return err
	}
	p := httpadmin.PageOf(c)
	rows, err := h.q.ListAdminBroadcasts(c.Context(), store.ListAdminBroadcastsParams{
		Limit: int32(p.PerPage), Offset: int32(min(p.Offset(), 1<<30)), //nolint:gosec // G115: bounded by PageOf
	})
	if err != nil {
		return err
	}
	items := make([]*jsonx.OrderedMap, 0, len(rows))
	for _, r := range rows {
		items = append(items, broadcastJSON(store.AdminBroadcast{
			ID: r.ID, Title: r.Title, Body: r.Body, ActionUrl: r.ActionUrl, Audience: r.Audience,
			AudienceMeta: r.AudienceMeta, Status: r.Status, CursorUserID: r.CursorUserID, Recipients: r.Recipients,
			CreatedBy: r.CreatedBy, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt, CreatedAt: r.CreatedAt,
			UpdatedAt: r.UpdatedAt,
		}, r.AdminName))
	}
	return httpadmin.OK(c, httpadmin.Page(items, p, int(total)))
}

// Show is GET /broadcasts/:id (the form polls it while the job runs).
func (h *Handlers) Show(c fiber.Ctx) error {
	id, ok := httpadmin.ID(c, "id")
	if !ok {
		return httpadmin.NotFound("Broadcast")
	}
	b, err := h.q.GetAdminBroadcast(c.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		return httpadmin.NotFound("Broadcast")
	}
	if err != nil {
		return err
	}
	return httpadmin.OK(c, broadcastJSON(b, sql.NullString{}))
}

// audience is a validated target: who gets the broadcast and how many they are right now.
type audience struct {
	kind       string
	meta       meta
	filters    segments.Filters
	recipients int64
	pushReach  int64
	unmatched  []string // normalised mobiles with no (unblocked) account
}

// suppressed applies the admin aggregates' k-anonymity floor to a segment's size (segments.MinGroup).
func (a audience) suppressed() bool {
	return a.kind == AudienceSegment && a.recipients < segments.MinGroup
}

func audienceRules() validation.Rules {
	return validation.Rules{
		validation.F("audience", "required", validation.In(AudienceAll, AudienceSegment, AudienceMobiles)),
		validation.F("segment_id", "nullable|integer"),
		validation.F("mobiles", "nullable|array"),
	}
}

// resolve reads {audience, segment_id?, mobiles?} into an audience with its counts at now.
func (h *Handlers) resolve(c fiber.Ctx, data phpval.Map) (audience, error) {
	var body struct {
		SegmentID uint64   `json:"segment_id"`
		Mobiles   []string `json:"mobiles"`
	}
	if err := json.NewDecoder(bytes.NewReader(c.Body())).Decode(&body); err != nil {
		return audience{}, httpadmin.FieldError("audience", "The audience is invalid.")
	}
	ctx, now := c.Context(), httpadmin.Now(c)
	a := audience{kind: httpadmin.String(data, "audience")}
	switch a.kind {
	case AudienceMobiles:
		mobiles, bad := NormalizeMobiles(body.Mobiles)
		switch {
		case bad > 0:
			return a, httpadmin.FieldError("mobiles", fmt.Sprintf("%d of the mobile numbers are not valid Iranian mobile numbers.", bad))
		case len(mobiles) == 0:
			return a, httpadmin.FieldError("mobiles", "The mobiles field is required.")
		case len(mobiles) > MaxMobiles:
			return a, httpadmin.FieldError("mobiles", fmt.Sprintf("The mobiles may not have more than %d numbers.", MaxMobiles))
		}
		rows, err := h.q.ListBroadcastUsersByMobile(ctx, nullStrings(mobiles))
		if err != nil {
			return a, err
		}
		found := map[string]bool{}
		for _, r := range rows {
			a.meta.UserIDs = append(a.meta.UserIDs, r.ID)
			found[r.Mobile.String] = true
		}
		for _, m := range mobiles {
			if !found[m] {
				a.unmatched = append(a.unmatched, m)
			}
		}
		a.meta.Requested = len(mobiles)
		a.recipients = int64(len(a.meta.UserIDs))
		if a.recipients > 0 {
			if a.pushReach, err = h.q.CountBroadcastPushUsers(ctx, a.meta.UserIDs); err != nil {
				return a, err
			}
		}
		return a, nil
	case AudienceSegment:
		if body.SegmentID == 0 {
			return a, httpadmin.FieldError("segment_id", "The segment id field is required.")
		}
		s, err := h.q.GetAdminSegment(ctx, body.SegmentID)
		if errors.Is(err, sql.ErrNoRows) {
			return a, httpadmin.FieldError("segment_id", "The selected segment id is invalid.")
		}
		if err != nil {
			return a, err
		}
		f, ok := segments.Parse(s.Filters)
		if !ok {
			return a, httpadmin.FieldError("segment_id", "The selected segment id is invalid.")
		}
		if f.Status == "blocked" {
			// A broadcast never reaches a blocked account (the audience queries keep blocked_at IS NULL), so a
			// blocked-users segment would silently turn into every unblocked user. Refuse it instead.
			return a, httpadmin.FieldError("segment_id", "A segment of blocked users cannot receive a broadcast.")
		}
		a.filters = f
		a.meta = meta{SegmentID: s.ID, SegmentName: s.Name, Filters: filterMap(f)}
	}
	var err error
	if a.recipients, err = h.q.CountBroadcastAudience(ctx, countParams(a.filters, now, false)); err != nil {
		return a, err
	}
	if a.pushReach, err = h.q.CountBroadcastAudience(ctx, countParams(a.filters, now, true)); err != nil {
		return a, err
	}
	return a, nil
}

func filterMap(f segments.Filters) map[string]string {
	out := map[string]string{}
	for _, k := range segments.Keys {
		if v := f.Get(k); v != "" {
			out[k] = v
		}
	}
	return out
}

func nullStrings(in []string) []sql.NullString {
	out := make([]sql.NullString, len(in))
	for i, s := range in {
		out[i] = sql.NullString{String: s, Valid: true}
	}
	return out
}

func countParams(f segments.Filters, now time.Time, pushOnly bool) store.CountBroadcastAudienceParams {
	p := f.CountParams(now)
	flag := 0
	if pushOnly {
		flag = 1
	}
	return store.CountBroadcastAudienceParams{
		CreatedFrom: p.CreatedFrom, CreatedTo: p.CreatedTo, Plan: p.Plan, Churn: p.Churn, Mode: p.Mode,
		DataQuality: p.DataQuality, MainWarning: p.MainWarning, ActiveSince: p.ActiveSince,
		InactiveBefore: p.InactiveBefore, PushOnly: flag,
	}
}

// previewJSON is what the form shows before the admin confirms. A small segment's counts are withheld; the
// numbers that matched no account are listed only for a role that may see the user list.
func previewJSON(c fiber.Ctx, a audience) *jsonx.OrderedMap {
	var recipients, reach any = a.recipients, a.pushReach
	if a.suppressed() {
		recipients, reach = nil, nil
	}
	out := jsonx.Obj("audience", a.kind, "recipients", recipients, "push_reach", reach, "suppressed", a.suppressed())
	if a.kind == AudienceMobiles {
		out.Set("requested", a.meta.Requested)
		out.Set("unmatched", len(a.unmatched))
		var list any
		if httpadmin.Can(c, httpadmin.CapUsers, httpadmin.LevelView) {
			list = append([]string{}, a.unmatched...)
		}
		out.Set("unmatched_mobiles", list)
	}
	return out
}

// Preview is POST /broadcasts/preview {audience, segment_id?, mobiles?}: how many users the broadcast would reach
// and how many of them have notifications on. Writes nothing.
func (h *Handlers) Preview(c fiber.Ctx) error {
	data, err := form.Validate(c, audienceRules())
	if err != nil {
		return err
	}
	a, err := h.resolve(c, data)
	if err != nil {
		return err
	}
	return httpadmin.OK(c, previewJSON(c, a))
}

// ValidPath reports whether s is a plain in-app path ("/x"): never another host, a scheme or a control character.
func ValidPath(s string) bool {
	return strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") && !strings.ContainsAny(s, "\\\r\n\t ") &&
		!strings.Contains(s, "://")
}

// Store is POST /broadcasts {title{…}, body{…}?, action_url?, audience, segment_id?, mobiles?} → 201. The row is
// written and the fan-out job queued; the response is the queued broadcast.
func (h *Handlers) Store(c fiber.Ctx) error {
	rules := form.Translatable(c, "title", true, maxTitle)
	rules = append(rules, form.Translatable(c, "body", false, maxBody)...)
	rules = append(rules, validation.F("action_url", "nullable|string|max:255"))
	rules = append(rules, audienceRules()...)
	data, err := form.Validate(c, rules, func(in phpval.Map, add form.Add) error {
		if v, ok := in.Get("action_url"); ok && v != nil {
			if s, _ := v.(string); s != "" && !ValidPath(s) {
				add("action_url", "The action url must be a path inside the app, like /home.")
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	a, err := h.resolve(c, data)
	if err != nil {
		return err
	}
	if a.kind == AudienceMobiles && a.recipients == 0 {
		return httpadmin.FieldError("mobiles", "None of the mobile numbers belongs to an active account.")
	}
	rawMeta, err := json.Marshal(a.meta)
	if err != nil {
		return err
	}
	var by sql.NullInt64
	if adm := httpadmin.CurrentAdmin(c); adm != nil {
		by = sql.NullInt64{Int64: int64(adm.ID), Valid: true} //nolint:gosec // G115: ids fit int64
	}
	now := httpadmin.Now(c)
	lastID, err := h.q.CreateAdminBroadcast(c.Context(), store.CreateAdminBroadcastParams{
		Title: form.ReqJSON(data, "title"), Body: form.Clean(data, "body"), ActionUrl: form.Str(data, "action_url"),
		Audience: a.kind, AudienceMeta: rawMeta, CreatedBy: by, Now: httpadmin.DBTime(now),
	})
	if err != nil {
		return err
	}
	id := uint64(lastID) //nolint:gosec // G115: auto-increment id
	// The audit row carries the audience kind and its size, never a number or the text.
	httpadmin.Audit(c, h.logger, "broadcast.create", "broadcast", id,
		slog.String("audience", a.kind), slog.Int64("recipients", a.recipients))
	if err := h.jobs.DispatchWith(c.Context(), JobBroadcast, jobPayload{ID: id}); err != nil {
		// Nothing was sent: say so on the row instead of leaving it queued for ever.
		if ferr := h.q.FinishAdminBroadcast(c.Context(), store.FinishAdminBroadcastParams{
			Status: StatusFailed, Now: httpadmin.DBTime(now), ID: id}); ferr != nil {
			h.logger.ErrorContext(c.Context(), "broadcast: mark failed", slog.Uint64("broadcast", id), slog.String("error", ferr.Error()))
		}
		return fmt.Errorf("broadcasts: queue %d: %w", id, err)
	}
	b, err := h.q.GetAdminBroadcast(c.Context(), id)
	if err != nil {
		return err
	}
	return httpadmin.Created(c, broadcastJSON(b, sql.NullString{}), "Broadcast queued.")
}

var digitFold = strings.NewReplacer(
	"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
	"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9",
	" ", "", "-", "", "\u200c", "", "(", "", ")", "",
)

// NormalizeMobile turns one typed number into users.mobile's form (09xxxxxxxxx): Persian and Arabic digits, spaces
// and dashes, and the +98 / 0098 / 98 / bare-9 spellings are accepted.
func NormalizeMobile(s string) (string, bool) {
	s = digitFold.Replace(strings.TrimSpace(s))
	switch {
	case strings.HasPrefix(s, "+98"):
		s = "0" + s[3:]
	case strings.HasPrefix(s, "0098"):
		s = "0" + s[4:]
	case strings.HasPrefix(s, "98") && len(s) == 12:
		s = "0" + s[2:]
	case strings.HasPrefix(s, "9") && len(s) == 10:
		s = "0" + s
	}
	if len(s) != 11 || !strings.HasPrefix(s, "09") {
		return "", false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	return s, true
}

// NormalizeMobiles normalises a list (an entry may hold several numbers split by commas, semicolons or lines),
// drops duplicates and empty entries, and counts the entries that are not a mobile number.
func NormalizeMobiles(in []string) (out []string, invalid int) {
	seen := map[string]bool{}
	for _, entry := range in {
		for _, part := range strings.FieldsFunc(entry, func(r rune) bool { return slices.Contains([]rune(",;،\n\r\t"), r) }) {
			if strings.TrimSpace(part) == "" {
				continue
			}
			m, ok := NormalizeMobile(part)
			if !ok {
				invalid++
				continue
			}
			if !seen[m] {
				seen[m] = true
				out = append(out, m)
			}
		}
	}
	return out, invalid
}
