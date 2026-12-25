package mcp

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
)

// Rooms and zones may have corners. The API keeps them in the item's own frame (from its centre,
// before rotation); tools talk about them in floor coordinates, like every other position.

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	case int:
		return float64(n), true
	}
	return 0, false
}

func corners(v any) ([][2]float64, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, errors.New("points must be an array of {x, y}")
	}
	out := make([][2]float64, 0, len(list))
	for _, e := range list {
		m, _ := e.(map[string]any)
		x, okX := number(m["x"])
		y, okY := number(m["y"])
		if !okX || !okY {
			return nil, errors.New("points must be an array of {x, y}")
		}
		out = append(out, [2]float64{x, y})
	}
	return out, nil
}

func pointMaps(pts [][2]float64) []any {
	out := make([]any, len(pts))
	for i, p := range pts {
		out[i] = map[string]any{"x": math.Round(p[0]*100) / 100, "y": math.Round(p[1]*100) / 100}
	}
	return out
}

// framePoints turns the corners given for an item into its frame and box.
func framePoints(it map[string]any) error {
	v, ok := it["points"]
	if !ok {
		return nil
	}
	if v == nil {
		it["points"] = []any{}
		return nil
	}
	pts, err := corners(v)
	if err != nil || len(pts) == 0 {
		return err
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range pts {
		minX, maxX = min(minX, p[0]), max(maxX, p[0])
		minY, maxY = min(minY, p[1]), max(maxY, p[1])
	}
	cx, cy := (minX+maxX)/2, (minY+maxY)/2
	for i := range pts {
		pts[i][0] -= cx
		pts[i][1] -= cy
	}
	// A flat shape still needs a size here: the API then says what is wrong with it.
	it["x"], it["y"], it["w"], it["h"], it["rotation"] = cx, cy, max(maxX-minX, 1), max(maxY-minY, 1), 0
	it["points"] = pointMaps(pts)
	return nil
}

// scalePoints stretches the corners of an item whose width or height is about to change.
func scalePoints(it, change map[string]any) {
	pts, err := corners(it["points"])
	if err != nil || len(pts) == 0 {
		return
	}
	for axis, k := range []string{"w", "h"} {
		size, ok := number(change[k])
		old, had := number(it[k])
		if !ok || !had || old <= 0 {
			continue
		}
		for i := range pts {
			pts[i][axis] *= size / old
		}
	}
	it["points"] = pointMaps(pts)
}

// getFloor returns a floor with its corners in floor coordinates.
func getFloor(c *caller, a args) (any, error) {
	ws, err := a.need("workspaceId")
	if err != nil {
		return nil, err
	}
	fid, err := a.need("floorId")
	if err != nil {
		return nil, err
	}
	raw, err := c.do(http.MethodGet, "/v1/workspaces/"+p(ws)+"/office/floors/"+p(fid), nil, nil)
	if err != nil {
		return nil, err
	}
	var floor map[string]any
	if err := json.Unmarshal(raw, &floor); err != nil {
		return nil, err
	}
	layout, _ := floor["layout"].([]any)
	for _, e := range layout {
		it, _ := e.(map[string]any)
		pts, err := corners(it["points"])
		if err != nil || len(pts) == 0 {
			continue
		}
		x, _ := number(it["x"])
		y, _ := number(it["y"])
		deg, _ := number(it["rotation"])
		sin, cos := math.Sincos(deg * math.Pi / 180)
		for i, q := range pts {
			pts[i] = [2]float64{x + q[0]*cos - q[1]*sin, y + q[0]*sin + q[1]*cos}
		}
		it["points"] = pointMaps(pts)
	}
	return floor, nil
}
