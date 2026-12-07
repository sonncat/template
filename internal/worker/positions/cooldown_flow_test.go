package positions

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/sonncat/template/internal/model"
)

func TestCooldownAcrossScans(t *testing.T) {
	now := time.Date(2026, time.November, 29, 12, 0, 0, 0, time.UTC)

	first := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}
	second := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}

	reader := newMockStaleReader(t, []model.StaleTrip{first, second})
	scanner := NewScanner(reader, time.Minute, 2, testLogger())
	scanner.ConfigureRequestCooldown(30*time.Second, func() time.Time {
		return now
	})

	ctrl := gomock.NewController(t)
	push := NewMockpositionRequester(ctrl)

	push.EXPECT().
		RequestPosition(gomock.Any(), first.TripID, first.DriverID).
		Return(nil).
		Times(2)

	push.EXPECT().
		RequestPosition(gomock.Any(), second.TripID, second.DriverID).
		Return(nil).
		Times(2)

	pool := NewWorkerPool(context.Background(), scanner, push, time.Second, testLogger())
	defer pool.Cancel()

	// Обрабатываем задачу из очереди без отдельной горутины
	processNext := func() {
		t.Helper()

		select {
		case item := <-scanner.queue.channel:
			if !scanner.queue.claim(item) {
				t.Fatal("could not claim queued task")
			}

			pool.processTask(item)

		default:
			t.Fatal("expected a task in the queue")
		}
	}

	// На первом проходе обе поездки отправляются
	scanner.Scan(context.Background())
	processNext()
	processNext()

	// До окончания паузы повторных задач быть не должно
	now = now.Add(30*time.Second - time.Nanosecond)
	scanner.Scan(context.Background())

	if got := len(scanner.queue.channel); got != 0 {
		t.Fatalf("queue length during cooldown = %d, want 0", got)
	}

	// После окончания паузы обе поездки снова можно опросить
	now = now.Add(time.Nanosecond)
	scanner.Scan(context.Background())
	processNext()
	processNext()
}

func TestWorkerSkipsTaskIfCooldownStartedAfterEnqueue(t *testing.T) {
	now := time.Date(2026, time.November, 29, 12, 0, 0, 0, time.UTC)

	trip := model.StaleTrip{
		TripID:   uuid.New(),
		DriverID: uuid.New(),
	}

	reader := newMockStaleReader(t, []model.StaleTrip{trip})
	scanner := NewScanner(reader, time.Minute, 1, testLogger())
	scanner.ConfigureRequestCooldown(30*time.Second, func() time.Time {
		return now
	})

	scanner.Scan(context.Background())

	// Имитирует начало паузы после постановки задачи в очередь
	scanner.cooldown.mark(trip.TripID)

	ctrl := gomock.NewController(t)
	push := NewMockpositionRequester(ctrl)

	pool := NewWorkerPool(context.Background(), scanner, push, time.Second, testLogger())
	pool.Start(1)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := pool.Stop(ctx); err != nil {
		t.Fatalf("stop pool: %v", err)
	}

	scanner.queue.mu.Lock()
	_, pending := scanner.queue.pending[trip.TripID]
	scanner.queue.mu.Unlock()

	if pending {
		t.Error("skipped task remains pending")
	}
}

func TestCooldownAfterFailedAttempt(t *testing.T) {
	tests := []struct {
		name      string
		makePanic bool
	}{
		{
			name: "push returns error",
		},
		{
			name:      "push panics",
			makePanic: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := time.Date(2026, time.November, 29, 12, 0, 0, 0, time.UTC)

			trip := model.StaleTrip{
				TripID:   uuid.New(),
				DriverID: uuid.New(),
			}

			reader := newMockStaleReader(t, []model.StaleTrip{trip})
			scanner := NewScanner(reader, time.Minute, 1, testLogger())
			scanner.ConfigureRequestCooldown(30*time.Second, func() time.Time {
				return now
			})

			ctrl := gomock.NewController(t)
			push := NewMockpositionRequester(ctrl)

			push.EXPECT().
				RequestPosition(gomock.Any(), trip.TripID, trip.DriverID).
				DoAndReturn(func(context.Context, uuid.UUID, uuid.UUID) error {
					if tt.makePanic {
						panic("push panic")
					}

					return errors.New("push unavailable")
				}).
				Times(1)

			pool := NewWorkerPool(
				context.Background(),
				scanner,
				push,
				time.Second,
				testLogger(),
			)
			defer pool.Cancel()

			scanner.Scan(context.Background())

			var item *task
			select {
			case item = <-scanner.queue.channel:
			default:
				t.Fatal("expected a task in the queue")
			}

			if !scanner.queue.claim(item) {
				t.Fatal("could not claim queued task")
			}

			pool.processTask(item)

			if scanner.cooldown.ready(trip.TripID) {
				t.Error("trip is ready immediately after failed attempt")
			}

			now = now.Add(30 * time.Second)

			if !scanner.cooldown.ready(trip.TripID) {
				t.Error("trip is not ready after cooldown ends")
			}

			scanner.queue.mu.Lock()
			_, pending := scanner.queue.pending[trip.TripID]
			scanner.queue.mu.Unlock()

			if pending {
				t.Error("processed task remains pending")
			}
		})
	}
}
