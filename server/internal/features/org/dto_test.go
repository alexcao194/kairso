package org

import (
	"math"
	"testing"
)

func TestValidateLayout(t *testing.T) {
	ok := []LayoutItem{{ID: "a", Type: "desk", X: 10, Y: 10, W: 100, H: 50, Rotation: 450}, {ID: "b", Type: "chair", X: 10, Y: 60, W: 40, H: 40}}
	items, err := validateLayout(ok, 1600, 1000)
	if err != nil || items[0].Rotation != 90 {
		t.Fatalf("valid layout rejected or rotation not normalized: %v %v", err, items)
	}
	bad := map[string][]LayoutItem{
		"duplicate id": {{ID: "a", Type: "desk", W: 1, H: 1}, {ID: "a", Type: "desk", W: 1, H: 1}},
		"unknown type": {{ID: "a", Type: "rocket", W: 1, H: 1}},
		"zero size":    {{ID: "a", Type: "desk", W: 0, H: 1}},
		"NaN":          {{ID: "a", Type: "desk", X: math.NaN(), W: 1, H: 1}},
		"bad colour":   {{ID: "a", Type: "zone", W: 1, H: 1, Color: "#ff0000"}},
		"far away":     {{ID: "a", Type: "desk", X: 99999, W: 1, H: 1}},
	}
	for name, l := range bad {
		if _, err := validateLayout(l, 1600, 1000); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestSeatItemIDsOnlyChairs(t *testing.T) {
	ids := seatItemIDs([]LayoutItem{{ID: "c", Type: "chair"}, {ID: "d", Type: "desk"}, {ID: "s", Type: "sofa"}})
	if len(ids) != 1 || ids[0] != "c" {
		t.Fatalf("got %v", ids)
	}
}

func TestLayoutPoints(t *testing.T) {
	// An L drawn off-centre and turned a quarter: the box follows the shape, which stays in place.
	l := LayoutItem{ID: "r", Type: "room", X: 500, Y: 500, W: 1, H: 1, Rotation: 90, Points: []LayoutPoint{
		{X: 0, Y: 0}, {X: 200, Y: 0}, {X: 200, Y: 50}, {X: 100, Y: 50}, {X: 100, Y: 100}, {X: 0, Y: 100},
	}}
	items, err := validateLayout([]LayoutItem{l}, 1600, 1000)
	if err != nil {
		t.Fatal(err)
	}
	got := items[0]
	if got.X != 450 || got.Y != 600 || got.W != 200 || got.H != 100 || got.Points[0] != (LayoutPoint{X: -100, Y: -50}) {
		t.Errorf("got %+v", got)
	}
	again, err := validateLayout(items, 1600, 1000)
	if err != nil || again[0].X != got.X || again[0].Y != got.Y || again[0].Points[3] != got.Points[3] {
		t.Errorf("saving again must change nothing: %+v, %v", again, err)
	}
	for name, it := range map[string]LayoutItem{
		"two corners": {ID: "r", Type: "zone", W: 1, H: 1, Points: l.Points[:2]},
		"a line":      {ID: "r", Type: "zone", W: 1, H: 1, Points: []LayoutPoint{{}, {X: 10, Y: 10}, {X: 20, Y: 20}}},
		"not an area": {ID: "r", Type: "desk", W: 1, H: 1, Points: l.Points},
	} {
		if _, err := validateLayout([]LayoutItem{it}, 1600, 1000); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
