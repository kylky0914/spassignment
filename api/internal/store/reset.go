// reset.go holds Store's one destructive, unconditional operation. It backs
// the Import page's reset button — a dev/demo convenience for clearing a
// shared, publicly-reachable register between tries, not a feature with any
// confirmation of its own at this layer. See KNOWN_LIMITATIONS.md for why
// that is accepted rather than guarded here.
package store

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Reset truncates the assets table, removing every Asset. There is no undo.
func Reset(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "TRUNCATE assets")
	return err
}
