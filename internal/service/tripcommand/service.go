package tripcommand

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/sonncat/template/internal/model"
)

//go:generate go tool mockgen -source=service.go -destination=service_mocks_test.go -package=tripcommand

type transactionManager interface {
	Do(ctx context.Context, fn func(context.Context) error) error
}

type commandStore interface {
	LockAndCheck(ctx context.Context, commandID uuid.UUID) (bool, error)
	MarkProcessed(ctx context.Context, commandID, tripID uuid.UUID) error
}

type tripCreator interface {
	Execute(ctx context.Context, trip *model.Trip) (*model.Trip, error)
}

// Service создаёт поездку по команде с защитой от повторной доставки
type Service struct {
	tx        transactionManager
	commands  commandStore
	trips     tripCreator
	onCreated func(context.Context)
}

// New создаёт обработчик команды
func New(tx transactionManager, commands commandStore, trips tripCreator, onCreated func(context.Context)) *Service {
	return &Service{tx: tx, commands: commands, trips: trips, onCreated: onCreated}
}

// Execute возвращает true, если команда уже была обработана
func (s *Service) Execute(ctx context.Context, commandID uuid.UUID, trip *model.Trip) (bool, error) {
	if commandID == uuid.Nil || trip == nil {
		return false, fmt.Errorf("command ID and trip are required")
	}

	duplicate := false
	err := s.tx.Do(ctx, func(txCtx context.Context) error {
		processed, err := s.commands.LockAndCheck(txCtx, commandID)
		if err != nil {
			return fmt.Errorf("check command: %w", err)
		}
		if processed {
			duplicate = true
			return nil
		}
		created, err := s.trips.Execute(txCtx, trip)
		if err != nil {
			return fmt.Errorf("create trip: %w", err)
		}
		if err := s.commands.MarkProcessed(txCtx, commandID, created.ID); err != nil {
			return fmt.Errorf("mark command processed: %w", err)
		}
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("process command: %w", err)
	}
	if !duplicate && s.onCreated != nil {
		s.onCreated(ctx)
	}
	return duplicate, nil
}
