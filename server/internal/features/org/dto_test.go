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
