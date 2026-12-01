// Package stdlib is a test stub of github.com/jackc/pgx/v5/stdlib.
package stdlib

// Driver mirrors the driver registration target type.
type Driver struct{}

// GetDefaultDriver mirrors stdlib.GetDefaultDriver.
func GetDefaultDriver() Driver { return Driver{} }
