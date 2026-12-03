package users

// SetExportMaxRows lowers the CSV export cap for a test; the returned func restores it.
func SetExportMaxRows(n int) (restore func()) {
	old := exportMaxRows
	exportMaxRows = n
	return func() { exportMaxRows = old }
}
