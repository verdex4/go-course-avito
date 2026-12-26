package trip

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/verdex4/go-course-avito/internal/infra/postgres/transaction"
)

func (r *repo) SaveProcessedCommand(ctx context.Context, commandID, tripID uuid.UUID) (bool, error) {
	exec := transaction.GetExecutor(ctx, r.pool)

	query := `
		INSERT INTO processed_commands (command_id, trip_id)
		VALUES ($1, $2)
		ON CONFLICT (command_id) DO NOTHING
	`

	tag, err := exec.Exec(ctx, query, commandID, tripID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return false, nil
		}
		return false, fmt.Errorf("insert processed command: %w", err)
	}

	return tag.RowsAffected() > 0, nil
}
