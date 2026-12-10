package save

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/sonncat/template/internal/domain"
	"github.com/sonncat/template/internal/model"
)

func TestExecuteRejectsNaNCoordinatesBeforeTransaction(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*model.Position)
	}{
		{"latitude", func(v *model.Position) { v.Latitude = math.NaN() }},
		{"longitude", func(v *model.Position) { v.Longitude = math.NaN() }},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
			position := &model.Position{TripID: uuid.New(), RecordedAt: now}
			test.change(position)
			_, err := New(NewMockpositionRepository(ctrl), NewMocktxManager(ctrl), func() time.Time { return now }).Execute(context.Background(), position)
			var invalid *domain.ValidationError
			if !errors.As(err, &invalid) || invalid.Field != "coordinates" {
				t.Fatalf("Execute error = %v, want coordinate validation error", err)
			}
		})
	}
}
