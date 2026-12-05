package db

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// SQLSTATE codes the services react to.
const (
	codeUniqueViolation = "23505"
)

// IsUniqueViolation reports whether err is a unique-constraint violation on
// the named constraint (any constraint if constraint is ""). Services use it
// to turn expected conflicts, such as an email that is already registered,
// into a 409 instead of a 500.
func IsUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != codeUniqueViolation {
		return false
	}
	return constraint == "" || pgErr.ConstraintName == constraint
}

// Constraint names referenced from Go code.
const (
	ConstraintUsersEmail = "users_email_key"
)
