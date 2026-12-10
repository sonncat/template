//go:build integration

package repository_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sonncat/template/internal/infra/postgres/transaction"
	"github.com/sonncat/template/internal/model"
	"github.com/sonncat/template/internal/repository/trip"
	"github.com/sonncat/template/internal/service/tripcommand"
	createtrip "github.com/sonncat/template/internal/usecase/trip/create"
)

type failMarkStore struct {
	*repository.CommandsRepository
	err error
}

func (s failMarkStore) MarkProcessed(context.Context, uuid.UUID, uuid.UUID) error {
	return s.err
}

func commandTestPool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Fatal("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("connect to database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool, ctx
}

func commandTestTrip(t *testing.T, pool *pgxpool.Pool) *model.Trip {
	t.Helper()
	trip := &model.Trip{UserID: uuid.New(), DriverID: uuid.New(), Price: 100}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := pool.Exec(ctx, "DELETE FROM trips WHERE user_id = $1", trip.UserID); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	return trip
}

func TestCommandConcurrentDuplicateIntegration(t *testing.T) {
	pool, ctx := commandTestPool(t)
	trip := commandTestTrip(t, pool)
	commandID := uuid.New()
	tx := txmanager.NewPgxTxManager(pool)
	service := tripcommand.New(tx, repository.NewCommandsRepository(pool), createtrip.New(repository.NewTripsRepository(pool), tx), nil)
	type result struct {
		duplicate bool
		err       error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			copyTrip := *trip
			<-start
			duplicate, err := service.Execute(ctx, commandID, &copyTrip)
			results <- result{duplicate, err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	duplicates := 0
	for r := range results {
		if r.err != nil {
			t.Errorf("process command: %v", r.err)
		}
		if r.duplicate {
			duplicates++
		}
	}
	if duplicates != 1 {
		t.Errorf("duplicates = %d, want 1", duplicates)
	}
	var trips, commands int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM trips WHERE user_id = $1", trip.UserID).Scan(&trips); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM processed_commands WHERE command_id = $1", commandID).Scan(&commands); err != nil {
		t.Fatal(err)
	}
	if trips != 1 || commands != 1 {
		t.Errorf("trips = %d, commands = %d; want 1 each", trips, commands)
	}
}

func TestCommandMarkFailureRollsBackIntegration(t *testing.T) {
	pool, ctx := commandTestPool(t)
	trip := commandTestTrip(t, pool)
	commandID := uuid.New()
	tx := txmanager.NewPgxTxManager(pool)
	store := repository.NewCommandsRepository(pool)
	creator := createtrip.New(repository.NewTripsRepository(pool), tx)
	want := errors.New("mark failed")
	service := tripcommand.New(tx, failMarkStore{CommandsRepository: store, err: want}, creator, nil)
	if _, err := service.Execute(ctx, commandID, trip); !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM trips WHERE user_id = $1", trip.UserID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("trips after rollback = %d, want 0", count)
	}
	// Повтор после отката должен создать поездку
	retry := *trip
	retry.ID = uuid.Nil
	duplicate, err := tripcommand.New(tx, store, creator, nil).Execute(ctx, commandID, &retry)
	if err != nil || duplicate {
		t.Errorf("retry duplicate = %v, error = %v", duplicate, err)
	}
}
