package http

import (
	"github.com/gofiber/fiber/v3"

	"github.com/ritme/backend-go/internal/admin/broadcasts"
	"github.com/ritme/backend-go/internal/admin/httpadmin"
	"github.com/ritme/backend-go/internal/auth"
)

// Admin broadcasts («اعلان گروهی», goose 00139) under /api/admin/v1/broadcasts — docs/go-migration/admin-api.md
// «Broadcasts». The fan-out job admin.broadcast writes inbox rows; the inbox push sender (routes_care.go) delivers.
func init() {
	Register("admin_broadcasts", func(r fiber.Router, d *Deps) {
		if d.DB == nil {
			return
		}
		kit := httpadmin.Wire(d.Config.App.Env, d.DB, d.Cache, d.Logger)
		jobs := auth.Jobs(r, d.Cache, d.Logger)
		broadcasts.NewFanout(d.DB, d.Logger).RegisterJobs(jobs, tehranNow)
		broadcasts.New(d.DB, jobs, d.Logger).Routes(func(method, path string, chain httpadmin.Chain) {
			httpadmin.Handle(r, method, httpadmin.Prefix+path, chain)
		}, kit)
	})
}
