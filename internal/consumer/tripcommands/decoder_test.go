package tripcommands

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func TestDecodeCommand(t *testing.T) {
	commandID, userID, driverID := uuid.New(), uuid.New(), uuid.New()
	valid := map[string]any{
		"command_id": commandID.String(), "user_id": userID.String(), "driver_id": driverID.String(),
		"start_point": map[string]float64{"latitude": 0, "longitude": 0},
		"end_point":   map[string]float64{"latitude": 59.9, "longitude": 30.3},
		"price":       0, "issued_at": "2026-12-10T12:00:00Z", "future_field": true,
	}
	encode := func(value any) []byte {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	id, trip, err := DecodeCommand(encode(valid))
	if err != nil {
		t.Fatal(err)
	}
	if id != commandID || trip.UserID != userID || trip.DriverID != driverID || trip.Price != 0 || trip.StartLatitude != 0 {
		t.Errorf("unexpected command: %v %+v", id, trip)
	}
	type testCase struct {
		name string
		data []byte
	}
	tests := make([]testCase, 0, 10)
	tests = append(tests,
		testCase{"invalid json", []byte("{")},
		testCase{"trailing object", append(encode(valid), []byte(" {}")...)},
		testCase{"null", []byte("null")},
	)
	for _, field := range []string{"command_id", "user_id", "driver_id", "start_point", "end_point", "price", "issued_at"} {
		copyMap := make(map[string]any, len(valid))
		for k, v := range valid {
			copyMap[k] = v
		}
		delete(copyMap, field)
		tests = append(tests, testCase{"missing " + field, encode(copyMap)})
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := DecodeCommand(tc.data); err == nil {
				t.Error("expected error")
			}
		})
	}
}
