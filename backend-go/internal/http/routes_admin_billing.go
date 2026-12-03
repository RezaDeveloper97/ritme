package http

import (
	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/admin/billing"
	"github.com/ritme/backend-go/internal/admin/httpadmin"
	"github.com/ritme/backend-go/internal/plus"
)

// Admin «اشتراک‌ها و پرداخت» (B-N2-09) under /api/admin/v1/plus/* — docs/go-migration/admin-api.md §15. Reads: any
// active admin; writes (plans, discount codes, settings, extensions): super admin. Ritme has no refunds (2026-12-03):
// there is no refund route; `refunded` stays only as a status old rows may hold.
func init() {
	Register("admin_billing", func(r fiber.Router, d *Deps) {
		kit := httpadmin.Wire(d.Config.App.Env, d.DB, d.Cache, d.Logger)
		svc := plus.NewService(d.DB, d.Config.Plus, nil, d.Logger) // settings only: no checkout from here
		billing.New(d.DB, svc, d.Logger).Routes(func(method, path string, chain httpadmin.Chain) {
			httpadmin.Handle(r, method, httpadmin.Prefix+path, chain)
		}, kit)
	})
}
