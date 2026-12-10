package trip

import (
	"errors"
	"math"
	"testing"

	"github.com/google/uuid"

	"github.com/sonncat/template/internal/domain/validation"
)

func TestValidateRejectsNaNCoordinates(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Trip)
		field  string
	}{
		{"start latitude", func(v *Trip) { v.StartLatitude = math.NaN() }, testStartPointField},
		{"start longitude", func(v *Trip) { v.StartLongitude = math.NaN() }, testStartPointField},
		{"end latitude", func(v *Trip) { v.EndLatitude = math.NaN() }, testEndPointField},
		{"end longitude", func(v *Trip) { v.EndLongitude = math.NaN() }, testEndPointField},
	} {
		t.Run(test.name, func(t *testing.T) {
			value := &Trip{UserID: uuid.New(), DriverID: uuid.New()}
			test.change(value)
			var invalid *validation.Error
			if err := value.Validate(); !errors.As(err, &invalid) || invalid.Field != test.field {
				t.Fatalf("Validate error = %v, want field %q", err, test.field)
			}
		})
	}
}
