package tripcommand

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/sonncat/template/internal/model"
)

func TestExecuteCreatesAndMarksCommand(t *testing.T) {
	ctrl := gomock.NewController(t)
	tx := NewMocktransactionManager(ctrl)
	store := NewMockcommandStore(ctrl)
	creator := NewMocktripCreator(ctrl)
	commandID, tripID := uuid.New(), uuid.New()
	input := &model.Trip{}
	created := &model.Trip{ID: tripID}
	tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) })
	gomock.InOrder(
		store.EXPECT().LockAndCheck(gomock.Any(), commandID).Return(false, nil),
		creator.EXPECT().Execute(gomock.Any(), input).Return(created, nil),
		store.EXPECT().MarkProcessed(gomock.Any(), commandID, tripID).Return(nil),
	)
	duplicate, err := New(tx, store, creator, nil).Execute(context.Background(), commandID, input)
	if err != nil || duplicate {
		t.Errorf("duplicate = %v, error = %v", duplicate, err)
	}
}

func TestExecuteSkipsDuplicate(t *testing.T) {
	ctrl := gomock.NewController(t)
	tx := NewMocktransactionManager(ctrl)
	store := NewMockcommandStore(ctrl)
	creator := NewMocktripCreator(ctrl)
	commandID := uuid.New()
	tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) })
	store.EXPECT().LockAndCheck(gomock.Any(), commandID).Return(true, nil)
	duplicate, err := New(tx, store, creator, nil).Execute(context.Background(), commandID, &model.Trip{})
	if err != nil || !duplicate {
		t.Errorf("duplicate = %v, error = %v", duplicate, err)
	}
}

func TestExecutePropagatesMarkError(t *testing.T) {
	ctrl := gomock.NewController(t)
	tx := NewMocktransactionManager(ctrl)
	store := NewMockcommandStore(ctrl)
	creator := NewMocktripCreator(ctrl)
	commandID, tripID := uuid.New(), uuid.New()
	want := errors.New("database failure")
	tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) })
	store.EXPECT().LockAndCheck(gomock.Any(), commandID).Return(false, nil)
	creator.EXPECT().Execute(gomock.Any(), gomock.Any()).Return(&model.Trip{ID: tripID}, nil)
	store.EXPECT().MarkProcessed(gomock.Any(), commandID, tripID).Return(want)
	duplicate, err := New(tx, store, creator, nil).Execute(context.Background(), commandID, &model.Trip{})
	if duplicate || !errors.Is(err, want) {
		t.Errorf("duplicate = %v, error = %v; want %v", duplicate, err, want)
	}
}
