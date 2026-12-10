package trip

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/sonncat/template/internal/domain/validation"
)

const (
	testStartPointField = "start_point"
	testEndPointField   = "end_point"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name      string
		change    func(*Trip)
		wantField string
	}{
		{
			name:   "valid trip",
			change: func(*Trip) {},
		},
		{
			name: "zero coordinates are valid",
			change: func(trip *Trip) {
				trip.StartLatitude = 0
				trip.StartLongitude = 0
				trip.EndLatitude = 0
				trip.EndLongitude = 0
			},
		},
		{
			name:   "zero price is valid",
			change: func(trip *Trip) { trip.Price = 0 },
		},
		{
			name:      "missing user",
			change:    func(trip *Trip) { trip.UserID = uuid.Nil },
			wantField: "user_id",
		},
		{
			name:      "missing driver",
			change:    func(trip *Trip) { trip.DriverID = uuid.Nil },
			wantField: "driver_id",
		},
		{
			name:      "negative price",
			change:    func(trip *Trip) { trip.Price = -1 },
			wantField: "price",
		},
		{
			name:      "invalid start latitude",
			change:    func(trip *Trip) { trip.StartLatitude = 91 },
			wantField: testStartPointField,
		},
		{
			name:      "invalid end longitude",
			change:    func(trip *Trip) { trip.EndLongitude = 181 },
			wantField: testEndPointField,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trip := &Trip{
				UserID:         uuid.New(),
				DriverID:       uuid.New(),
				StartLatitude:  59.9398,
				StartLongitude: 30.3146,
				EndLatitude:    59.9290,
				EndLongitude:   30.3626,
				Price:          1450,
			}

			tt.change(trip)
			err := trip.Validate()

			if tt.wantField == "" {
				if err != nil {
					t.Fatalf("Validate() error = %v, want nil", err)
				}
				return
			}

			var validationErr *validation.Error
			if !errors.As(err, &validationErr) {
				t.Fatalf("Validate() error = %v, want validation error", err)
			}
			if validationErr.Field != tt.wantField {
				t.Errorf("field = %q, want %q", validationErr.Field, tt.wantField)
			}
		})
	}
}
