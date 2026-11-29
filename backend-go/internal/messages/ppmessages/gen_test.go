package ppmessages

import (
	"flag"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// go test ./internal/messages/ppmessages -run TestSeedSQL -seed-out=<file> writes the VALUES rows of goose 00137 from
// Defs (base language fa, like the other rule seeds). Without the flag it does nothing.
var seedOut = flag.String("seed-out", "", "write the seed VALUES rows of Defs to this file")

func sqlString(s string) string {
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), "'", "''") + "'"
}

func TestSeedSQL(t *testing.T) {
	if *seedOut == "" {
		t.Skip("no -seed-out")
	}
	var b strings.Builder
	for i, d := range Defs {
		content, err := d.ContentJSON("fa")
		require.NoError(t, err)
		locked := "0"
		if d.Locked {
			locked = "1"
		}
		caps := "NULL, NULL"
		if d.CapDaily {
			caps = "1, 'day'"
		}
		b.WriteString("(" + strings.Join([]string{
			sqlString(d.Key), sqlString(d.Name), sqlString(d.Level), sqlString(d.Kind), strconv.Itoa(d.Prio),
			"'alerts_inbox'", sqlString(content), sqlString(d.ConditionsJSON()), "'[]'",
			"0, 50, " + caps + ", 0, 100, 'approved', 1, 1, 1, " + locked + ", NOW(), NOW()",
		}, ", ") + ")")
		if i < len(Defs)-1 {
			b.WriteString(",\n")
		}
	}
	require.NoError(t, os.WriteFile(*seedOut, []byte(b.String()+"\n"), 0o600))
}
