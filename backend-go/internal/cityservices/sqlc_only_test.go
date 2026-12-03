package cityservices

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSQLCOnly guards BE11-3 (backend-go/CLAUDE.md "sqlc only"): the package reads and writes through the generated
// queries of db/queries/cityservices (internal/cityservices/store), never a hand-built SQL string, so a renamed column
// fails `make sqlc` instead of a request at runtime.
func TestSQLCOnly(t *testing.T) {
	raw := regexp.MustCompile(`\.(QueryContext|QueryRowContext|ExecContext|PrepareContext)\(`)
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f) //nolint:gosec // G304: the package's own files
		require.NoError(t, err)
		for i, line := range strings.Split(string(b), "\n") {
			assert.False(t, raw.MatchString(line), "%s:%d builds SQL by hand: %s", f, i+1, strings.TrimSpace(line))
		}
	}
}
