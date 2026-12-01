// Package pgconn is a test stub of github.com/jackc/pgx/v5/pgconn.
package pgconn

// PgError mirrors pgconn.PgError.
type PgError struct {
	Severity         string
	Message          string
	Detail           string
	Hint             string
	Position         int32
	InternalPosition int32
	InternalQuery    string
	Where            string
	SchemaName       string
	TableName        string
	ColumnName       string
	DataTypeName     string
	ConstraintName   string
	File             string
	Line             int32
	Routine          string

	Code string
}

func (pe *PgError) Error() string { return pe.Message }

func (pe *PgError) SQLState() string { return pe.Code }

// CommandTag mirrors pgconn.CommandTag.
type CommandTag string

// SafeToRetry mirrors pgconn.SafeToRetry.
func SafeToRetry(err error) bool { return false }
