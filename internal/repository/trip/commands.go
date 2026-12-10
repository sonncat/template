package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonncat/template/internal/infra/postgres/transaction"
)

// CommandsRepository хранит идентификаторы обработанных команд
type CommandsRepository struct {
	pool *pgxpool.Pool
}

// NewCommandsRepository создаёт репозиторий команд
func NewCommandsRepository(pool *pgxpool.Pool) *CommandsRepository {
	return &CommandsRepository{pool: pool}
}

// LockAndCheck сериализует обработку одинаковых command_id внутри транзакции
func (r *CommandsRepository) LockAndCheck(ctx context.Context, commandID uuid.UUID) (bool, error) {
	if !txmanager.IsInTx(ctx) {
		return false, fmt.Errorf("checking command requires a transaction")
	}
	exec := txmanager.ExecutorFromContext(ctx, r.pool)
	if _, err := exec.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", commandID.String()); err != nil {
		return false, fmt.Errorf("lock command: %w", err)
	}
	var processed bool
	if err := exec.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM processed_commands WHERE command_id = $1)", commandID).Scan(&processed); err != nil {
		return false, fmt.Errorf("check processed command: %w", err)
	}
	return processed, nil
}

// MarkProcessed записывает команду и созданную поездку в текущей транзакции
func (r *CommandsRepository) MarkProcessed(ctx context.Context, commandID, tripID uuid.UUID) error {
	if !txmanager.IsInTx(ctx) {
		return fmt.Errorf("marking command requires a transaction")
	}
	_, err := txmanager.ExecutorFromContext(ctx, r.pool).Exec(ctx,
		"INSERT INTO processed_commands (command_id, trip_id) VALUES ($1, $2)", commandID, tripID)
	if err != nil {
		return fmt.Errorf("insert processed command: %w", err)
	}
	return nil
}
