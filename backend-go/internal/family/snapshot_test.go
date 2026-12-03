package family

import (
	"database/sql"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/valyala/fasthttp"
)

// BE09-14: in Fiber v3 c.Context() does not carry c's locals, so a service handed c.Context() got a fresh loader per
// call. RequestContext puts the request's loader on that context.
func TestRequestContext_SharesTheRequestLoader(t *testing.T) {
	app := fiber.New()
	c := app.AcquireCtx(&fasthttp.RequestCtx{})
	defer app.ReleaseCtx(c)
	db, other := &sql.DB{}, &sql.DB{}

	assert.NotSame(t, Request(c.Context(), db, nil), Request(c.Context(), db, nil), "a bare c.Context() is not memoised")

	ctx := RequestContext(c, db, nil)
	l := Request(ctx, db, nil)
	assert.Same(t, l, Request(ctx, db, nil))
	assert.Same(t, l, Request(c, db, nil), "the same loader as the fiber.Ctx path")
	assert.NotSame(t, l, Request(ctx, other, nil), "another connection never shares it")
}
