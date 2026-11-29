package migrations_test

import (
	"bufio"
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// replantPregnancyAlertSeed re-inserts the pregnancy_alert rule rows a migration file seeded (INSERT IGNORE, the
// file's own column list). goose 00136 deletes them at head and its Down is a no-op, so the tests of the migrations
// that seeded or edited them plant them back before walking those versions.
func replantPregnancyAlertSeed(t *testing.T, db *sql.DB, file string) {
	t.Helper()
	f, err := os.Open(file)
	require.NoError(t, err)
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 1<<22)
	header := ""
	byHeader := map[string][]string{}
	var order []string
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "INSERT") {
			header = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), "VALUES"))
			continue
		}
		tl := strings.TrimSpace(line)
		if !strings.HasPrefix(tl, "('pregnancy_alert',") || strings.HasPrefix(tl, "('pregnancy_alert', 'legend'") {
			continue
		}
		if _, ok := byHeader[header]; !ok {
			order = append(order, header)
		}
		byHeader[header] = append(byHeader[header], strings.TrimRight(tl, ",;"))
	}
	require.NoError(t, sc.Err())
	require.NotEmpty(t, order, file)
	for _, h := range order {
		h = strings.Replace(h, "INSERT IGNORE INTO", "INSERT INTO", 1)
		h = strings.Replace(h, "INSERT INTO", "INSERT IGNORE INTO", 1)
		_, err := db.Exec(h + " VALUES " + strings.Join(byHeader[h], ",\n"))
		require.NoError(t, err)
	}
}
