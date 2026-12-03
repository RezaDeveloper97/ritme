package billing

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/admin/content/form"
	"github.com/ritme/backend-go/internal/admin/httpadmin"
	"github.com/ritme/backend-go/internal/admin/store"
	"github.com/ritme/backend-go/internal/platform/jsonx"
	"github.com/ritme/backend-go/internal/plus"
)

var invoiceStatuses = []string{plus.InvoicePending, plus.InvoicePaid, plus.InvoiceFailed, plus.InvoiceExpired, plus.InvoiceRefunded}

// ListPayments is GET /plus/payments?status=all|pending|paid|failed|expired|refunded&gateway=&from=&to=&q= — the
// payment log: invoices (newest first) with their verified receipt. q matches the invoice reference, the bank
// reference or part of the mobile number. Card numbers are never returned. summary = paid / refunded totals of
// the filtered rows.
func (h *Handlers) ListPayments(c fiber.Ctx) error {
	status := c.Query("status")
	statusPattern := "%"
	for _, s := range invoiceStatuses {
		if s == status {
			statusPattern = s
		}
	}
	if statusPattern == "%" {
		status = SubAll
	}
	gateway := strings.TrimSpace(c.Query("gateway"))
	gwPattern := form.Exact(gateway)
	lo, hi, from, to := dateRange(c)
	search := strings.TrimSpace(digits(c.Query("q")))
	q := form.Contains(search)
	created := func() (sql.NullTime, sql.NullTime) {
		return sql.NullTime{Time: lo, Valid: true}, sql.NullTime{Time: hi, Valid: true}
	}
	cf, ct := created()
	total, err := h.q.AdminCountPlusInvoices(c.Context(), store.AdminCountPlusInvoicesParams{
		Status: statusPattern, Gateway: sql.NullString{String: gwPattern, Valid: true}, CreatedFrom: cf, CreatedTo: ct,
		Q: q, QRef: q, QMobile: sql.NullString{String: q, Valid: true},
	})
	if err != nil {
		return err
	}
	summary, err := h.q.AdminPlusInvoiceSummary(c.Context(), store.AdminPlusInvoiceSummaryParams{
		Status: statusPattern, Gateway: sql.NullString{String: gwPattern, Valid: true}, CreatedFrom: cf, CreatedTo: ct,
		Q: q, QRef: q, QMobile: sql.NullString{String: q, Valid: true},
	})
	if err != nil {
		return err
	}
	pg := httpadmin.PageOf(c)
	rows, err := h.q.AdminListPlusInvoices(c.Context(), store.AdminListPlusInvoicesParams{
		Status: statusPattern, Gateway: sql.NullString{String: gwPattern, Valid: true}, CreatedFrom: cf, CreatedTo: ct,
		Q: q, QRef: q, QMobile: sql.NullString{String: q, Valid: true},
		Limit: int32(pg.PerPage), Offset: int32(min(pg.Offset(), 1<<30)), //nolint:gosec // G115: bounded by PageOf
	})
	if err != nil {
		return err
	}
	gateways, err := h.q.AdminPlusGateways(c.Context())
	if err != nil {
		return err
	}
	at := now(c)
	items := make([]*jsonx.OrderedMap, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		var receipt any
		if r.ReceiptRefID.Valid {
			receipt = jsonx.Obj("ref_id", r.ReceiptRefID.String, "amount_rials", nullInt64(r.ReceiptAmountRials),
				"paid_at", httpadmin.Time(r.ReceiptPaidAt))
		}
		effective := r.Status
		if r.Status == plus.InvoicePending && !r.ExpiresAt.After(at) {
			effective = plus.InvoiceExpired
		}
		items = append(items, jsonx.Obj(
			"id", r.ID,
			"reference", r.Reference,
			"user", userJSON(r.UserID, r.UserName, r.UserMobile),
			"kind", r.Kind,
			"plan", planRef(r.PlanID, r.PlanCode, r.PlanTitle),
			"pack", packRef(r.CreditPackID, r.PackCode, r.PackTitle, r.Credits),
			"duration_months", r.DurationMonths,
			"status", r.Status,
			"effective_status", effective,
			"subtotal_rials", r.SubtotalRials,
			"discount_rials", r.DiscountRials,
			"vat_rate_bps", r.VatRateBps,
			"vat_rials", r.VatRials,
			"total_rials", r.TotalRials,
			"discount_code", httpadmin.NullString(r.DiscountCode),
			"gateway", httpadmin.NullString(r.Gateway),
			"receipt", receipt,
			"paid_at", httpadmin.Time(r.PaidAt),
			"created_at", httpadmin.Time(r.CreatedAt),
		))
	}
	gw := make([]string, 0, len(gateways))
	for _, g := range gateways {
		if g.Valid {
			gw = append(gw, g.String)
		}
	}
	page := httpadmin.Page(items, pg, int(total))
	page.Set("filters", jsonx.Obj("status", status, "gateway", gateway, "from", from, "to", to, "q", search))
	page.Set("summary", jsonx.Obj("paid_count", summary.PaidCount, "paid_rials", summary.PaidRials,
		"refunded_rials", summary.RefundedRials))
	page.Set("gateways", gw)
	page.Set("statuses", invoiceStatuses)
	return httpadmin.OK(c, page)
}

func (h *Handlers) paymentJSON(c fiber.Ctx, id uint64) (*jsonx.OrderedMap, error) {
	r, err := h.q.AdminGetPlusInvoice(c.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpadmin.NotFound("Payment")
	}
	if err != nil {
		return nil, err
	}
	subs, err := h.q.AdminPlusInvoiceSubscriptions(c.Context(), nullU64(id))
	if err != nil {
		return nil, err
	}
	subList := make([]any, 0, len(subs))
	for _, s := range subs {
		subList = append(subList, jsonx.Obj("id", s.ID, "status", s.Status, "source", s.Source,
			"starts_at", iso(s.StartsAt), "ends_at", iso(s.EndsAt)))
	}
	actions, err := h.actionsFor(c, "invoice", id)
	if err != nil {
		return nil, err
	}
	var receipt any
	if r.ReceiptRefID.Valid {
		receipt = jsonx.Obj("gateway", httpadmin.NullString(r.ReceiptGateway), "ref_id", r.ReceiptRefID.String,
			"amount_rials", nullInt64(r.ReceiptAmountRials), "paid_at", httpadmin.Time(r.ReceiptPaidAt))
	}
	return jsonx.Obj("payment", jsonx.Obj(
		"id", r.ID,
		"reference", r.Reference,
		"user", userJSON(r.UserID, r.UserName, r.UserMobile),
		"kind", r.Kind,
		"plan", planRef(r.PlanID, r.PlanCode, r.PlanTitle),
		"pack", packRef(r.CreditPackID, r.PackCode, r.PackTitle, r.Credits),
		"duration_months", r.DurationMonths,
		"status", r.Status,
		"currency", r.Currency,
		"subtotal_rials", r.SubtotalRials,
		"discount_rials", r.DiscountRials,
		"vat_rate_bps", r.VatRateBps,
		"vat_rials", r.VatRials,
		"total_rials", r.TotalRials,
		"discount_code", httpadmin.NullString(r.DiscountCode),
		"gateway", httpadmin.NullString(r.Gateway),
		"authority", httpadmin.NullString(r.Authority),
		"receipt", receipt,
		"expires_at", iso(r.ExpiresAt),
		"paid_at", httpadmin.Time(r.PaidAt),
		"created_at", httpadmin.Time(r.CreatedAt),
		"updated_at", httpadmin.Time(r.UpdatedAt),
		"subscriptions", subList,
		"actions", actions,
	)), nil
}

// ShowPayment is GET /plus/payments/:id: the invoice, its receipt (no card data), the subscription periods it
// bought and the admin actions on it.
func (h *Handlers) ShowPayment(c fiber.Ctx) error {
	id, ok := httpadmin.ID(c, "id")
	if !ok {
		return httpadmin.NotFound("Payment")
	}
	body, err := h.paymentJSON(c, id)
	if err != nil {
		return err
	}
	return httpadmin.OK(c, body)
}
