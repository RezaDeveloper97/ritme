package httpadmin_test

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ritme/backend-go/internal/admin/httpadmin"
)

func TestMaskMobile(t *testing.T) {
	ns := func(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
	assert.Equal(t, "0912•••4567", httpadmin.MaskMobile(ns("09121234567")))
	assert.Equal(t, "+989•••4567", httpadmin.MaskMobile(ns("+989121234567")))
	assert.Equal(t, "0912•••2345", httpadmin.MaskMobile(ns("091212345")), "9 digits: the shortest that keeps 4 + 4")
	assert.Equal(t, "•••", httpadmin.MaskMobile(ns("09121234")), "8 digits: fully hidden")
	assert.Equal(t, "۰۹۱۲•••۲۳۴۵", httpadmin.MaskMobile(ns("۰۹۱۲۱۲۳۴۵")), "cut in runes, never inside a multi-byte digit")
	assert.Nil(t, httpadmin.MaskMobile(ns("")))
	assert.Nil(t, httpadmin.MaskMobile(sql.NullString{}))
}
