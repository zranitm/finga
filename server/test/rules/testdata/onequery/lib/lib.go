// Package lib stands in for a library that runs one statement on the pool or transaction it is given, as idempotencypg does.
package lib

import (
	"context"

	"finga/pkg/dbx"
)

// Count is one statement on db.
func Count(ctx context.Context, db dbx.DBTX) error {
	_, err := db.Exec(ctx, "select count(*)")
	return err
}
