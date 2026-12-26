package craft

import (
	"context"
	"github.com/jackc/pgx/v5"
	"testing"
)

type nearby bool

func (n nearby) StationNearby(_ context.Context, _ pgx.Tx, _, _ string, _, _ int, kind string) (bool, error) {
	return bool(n) && kind == Workbench, nil
}

func TestStationOnlyRecipe(t *testing.T) {
	recipe := Recipe{RequiredStation: Workbench}
	for _, tc := range []struct {
		station *Station
		near    nearby
		want    error
	}{
		{nil, true, ErrStation}, {&Station{}, false, ErrStation}, {&Station{}, true, nil},
	} {
		s := Service{stations: tc.near}
		if err := s.checkStation(context.Background(), nil, "world", "player", recipe, tc.station); err != tc.want {
			t.Fatalf("%+v: %v", tc, err)
		}
	}
}
