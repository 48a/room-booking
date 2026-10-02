// Package migrate applies the embedded SQL migrations to the database.
package migrate

import (
	"errors"
	"fmt"
	"net/url"

	"room-booking/migrations"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

// pgxScheme is the URL scheme the pgx/v5 migration driver registers itself
// under. The application config carries a regular postgres:// URL, so the
// scheme is swapped before handing it to the migrator.
const pgxScheme = "pgx5"

// Up applies every pending migration. It is a no-op when the schema is already
// current. golang-migrate takes a lock on the database, so it is safe to call
// from several instances starting at the same time: one applies, the rest wait.
func Up(databaseURL string) error {
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("open migration source: %w", err)
	}

	target, err := pgxURL(databaseURL)
	if err != nil {
		_ = source.Close()
		return err
	}

	migrator, err := migrate.NewWithSourceInstance("iofs", source, target)
	if err != nil {
		_ = source.Close()
		return fmt.Errorf("init migrator: %w", err)
	}
	defer func() {
		sourceErr, databaseErr := migrator.Close()
		_ = sourceErr
		_ = databaseErr
	}()

	if err := migrator.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// pgxURL rewrites a postgres:// connection URL to the scheme expected by the
// pgx/v5 migration driver, leaving host, credentials and query options intact.
func pgxURL(databaseURL string) (string, error) {
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		return "", fmt.Errorf("parse database url: %w", err)
	}
	parsed.Scheme = pgxScheme
	return parsed.String(), nil
}
