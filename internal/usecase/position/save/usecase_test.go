package save

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/sonncat/template/internal/domain"
	"github.com/sonncat/template/internal/model"
)

func TestExecute(t *testing.T) {
	fixedNow := time.Date(2026, time.November, 18, 12, 0, 0, 0, time.UTC)

	t.Run("saves a valid position in a transaction", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := NewMockpositionRepository(ctrl)
		tx := NewMocktxManager(ctrl)

		position := &model.Position{
			TripID:     uuid.New(),
			Latitude:   59.93,
			Longitude:  30.33,
			RecordedAt: fixedNow.Add(-time.Minute),
		}

		tx.EXPECT().
			Do(gomock.Any(), gomock.Any()).
			DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
				return fn(ctx)
			})

		repo.EXPECT().
			SavePosition(gomock.Any(), position).
			Return(nil)

		got, err := New(repo, tx, func() time.Time { return fixedNow }).Execute(context.Background(), position)
		if err != nil {
			t.Fatalf("Execute() error = %v, want nil", err)
		}
		if got != position {
			t.Errorf("Execute() = %v, want %v", got, position)
		}
	})

	t.Run("rejects invalid coordinates before transaction", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := NewMockpositionRepository(ctrl)
		tx := NewMocktxManager(ctrl)

		position := &model.Position{
			TripID:     uuid.New(),
			Latitude:   91,
			Longitude:  30.33,
			RecordedAt: fixedNow,
		}

		_, err := New(repo, tx, func() time.Time { return fixedNow }).Execute(context.Background(), position)

		var validationErr *domain.ValidationError
		if !errors.As(err, &validationErr) {
			t.Fatalf("error = %v, want validation error", err)
		}
		if validationErr.Field != "coordinates" {
			t.Errorf("field = %q, want coordinates", validationErr.Field)
		}
	})

	t.Run("preserves repository error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := NewMockpositionRepository(ctrl)
		tx := NewMocktxManager(ctrl)

		position := &model.Position{
			TripID:     uuid.New(),
			Latitude:   59.93,
			Longitude:  30.33,
			RecordedAt: fixedNow,
		}

		tx.EXPECT().
			Do(gomock.Any(), gomock.Any()).
			DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
				return fn(ctx)
			})

		repo.EXPECT().
			SavePosition(gomock.Any(), position).
			Return(domain.ErrTripCompleted)

		_, err := New(repo, tx, func() time.Time { return fixedNow }).Execute(context.Background(), position)
		if !errors.Is(err, domain.ErrTripCompleted) {
			t.Errorf("error = %v, want ErrTripCompleted", err)
		}
	})
}

func TestExecuteRejectsPositionTooFarInFuture(t *testing.T) {
	fixedNow := time.Date(2026, time.November, 18, 12, 0, 0, 0, time.UTC)

	ctrl := gomock.NewController(t)
	repo := NewMockpositionRepository(ctrl)
	tx := NewMocktxManager(ctrl)

	position := &model.Position{
		TripID:     uuid.New(),
		Latitude:   59.93,
		Longitude:  30.33,
		RecordedAt: fixedNow.Add(2 * time.Minute),
	}

	_, err := New(repo, tx, func() time.Time { return fixedNow }).Execute(context.Background(), position)

	var validationErr *domain.ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("error = %v, want validation error", err)
	}
	if validationErr.Field != "recorded_at" {
		t.Errorf("field = %q, want recorded_at", validationErr.Field)
	}
}

func TestExecuteRecordedAtFutureBoundary(t *testing.T) {
	now := time.Date(2026, time.November, 18, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		offset  time.Duration
		wantErr bool
	}{
		{
			name:   "less than one minute ahead",
			offset: time.Minute - time.Nanosecond,
		},
		{
			name:   "exactly one minute ahead",
			offset: time.Minute,
		},
		{
			name:    "more than one minute ahead",
			offset:  time.Minute + time.Nanosecond,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := NewMockpositionRepository(ctrl)
			tx := NewMocktxManager(ctrl)

			position := &model.Position{
				TripID:     uuid.New(),
				Latitude:   59.93,
				Longitude:  30.33,
				RecordedAt: now.Add(tt.offset),
			}

			if !tt.wantErr {
				tx.EXPECT().
					Do(gomock.Any(), gomock.Any()).
					DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
						return fn(ctx)
					})

				repo.EXPECT().
					SavePosition(gomock.Any(), position).
					Return(nil)
			}

			clock := func() time.Time {
				return now
			}

			_, err := New(repo, tx, clock).Execute(context.Background(), position)

			if tt.wantErr {
				var validationErr *domain.ValidationError
				if !errors.As(err, &validationErr) {
					t.Fatalf("error = %v, want validation error", err)
				}
				if validationErr.Field != "recorded_at" {
					t.Errorf("field = %q, want recorded_at", validationErr.Field)
				}
				return
			}

			if err != nil {
				t.Fatalf("Execute() error = %v, want nil", err)
			}
		})
	}
}
