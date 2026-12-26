package mapstate

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Commit increments the clock only after all map and inventory work is done.
// The row lock lasts through commit, so a rollback cannot create a gap and
// concurrent edits in distant chunks only serialize at this final statement.
func Commit(ctx context.Context, tx pgx.Tx, gameID string, primary *Cell) error {
	var revision int64
	err := tx.QueryRow(ctx, `INSERT INTO map_revisions(game_id,revision) VALUES($1,1)
        ON CONFLICT(game_id) DO UPDATE SET revision=map_revisions.revision+1
        RETURNING revision`, gameID).Scan(&revision)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	primary.Revision = revision
	return nil
}
