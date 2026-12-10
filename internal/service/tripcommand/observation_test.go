package tripcommand

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/sonncat/template/internal/model"
)

func TestCreatedObservationFollowsSuccessfulCommit(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		duplicate bool
		commitErr error
		wantCalls int
	}{
		{name: "committed", wantCalls: 1},
		{name: "duplicate", duplicate: true},
		{name: "commit failure", commitErr: errors.New("commit failed")},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			tx := NewMocktransactionManager(ctrl)
			store := NewMockcommandStore(ctrl)
			creator := NewMocktripCreator(ctrl)
			id, tripID := uuid.New(), uuid.New()
			commitFinished := false
			tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
				if err := fn(ctx); err != nil {
					return err
				}
				commitFinished = true
				return scenario.commitErr
			})
			store.EXPECT().LockAndCheck(gomock.Any(), id).Return(scenario.duplicate, nil)
			if !scenario.duplicate {
				creator.EXPECT().Execute(gomock.Any(), gomock.Any()).Return(&model.Trip{ID: tripID}, nil)
				store.EXPECT().MarkProcessed(gomock.Any(), id, tripID).Return(nil)
			}
			calls := 0
			observer := func(context.Context) {
				if !commitFinished {
					t.Error("observation happened before commit returned")
				}
				calls++
			}
			duplicate, err := New(tx, store, creator, observer).Execute(context.Background(), id, &model.Trip{})
			if !errors.Is(err, scenario.commitErr) || duplicate != scenario.duplicate || calls != scenario.wantCalls {
				t.Fatalf("duplicate = %v, error = %v, observations = %d", duplicate, err, calls)
			}
		})
	}
}
