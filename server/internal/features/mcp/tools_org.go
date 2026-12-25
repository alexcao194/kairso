package mcp

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const wsPath = "/v1/workspaces/{workspaceId}"

var (
	hues        = []string{"blue", "violet", "pink", "rose", "orange", "amber", "green", "teal", "cyan"}
	layoutTypes = []string{
		"wall", "room", "zone", "door", "window", "column", "stairs", "elevator",
		"desk", "desk_l", "table_rect", "table_round", "chair", "sofa",
		"cabinet", "shelf", "locker", "bed", "plant", "printer", "tv", "whiteboard", "fridge", "server",
		"restroom", "kitchen", "label",
	}
	layoutItem = obj(nil, map[string]any{
		"id":   sProp("Item ID. Required for update/remove; optional for add (generated when left out)"),
		"type": enumProp("Kind of item (chair = a seat people can take)", layoutTypes...),
		"x":    map[string]any{"type": "number", "description": "Centre X in layout units (1 unit ≈ 1 cm)"},
		"y":    map[string]any{"type": "number", "description": "Centre Y in layout units"},
		"w":    map[string]any{"type": "number", "description": "Width"},
		"h":    map[string]any{"type": "number", "description": "Height"},
		"rotation": map[string]any{"type": "number", "description": "Degrees, clockwise. The person on a chair faces up at 0, right at 90, down at 180, left at 270: " +
			"a chair below its desk takes 0, one above it 180"},
		"points": arrProp("room or zone only: its corners in order, in floor coordinates like x and y, for an L shape or a cut corner. "+
			"x, y, w and h are then worked out from them. [] makes it a rectangle again",
			obj([]string{"x", "y"}, map[string]any{"x": map[string]any{"type": "number"}, "y": map[string]any{"type": "number"}})),
		"label":  sProp("Text shown on the item (room name, desk number, label text)"),
		"color":  enumProp("Colour, or empty for the default", append([]string{""}, hues...)...),
		"z":      iProp("Stacking order among overlapping items (higher on top)"),
		"locked": bProp("Locked items cannot be dragged on the web"),
	})
)

// orgTools covers custom roles, the org chart and the office map. Every call goes through the
// REST API as the key's owner, so the server applies the same permissions as on the web:
// any member reads; the holder manages roles; members.manage assigns them; org.manage edits
// the chart and the office; anyone may take or leave their own seat.
func orgTools() []tool {
	ws := func(extra map[string]any) map[string]any {
		return merge(map[string]any{"workspaceId": sProp("Workspace ID")}, extra)
	}
	hue := enumProp("Colour", hues...)
	return []tool{
		// ---- custom roles ----
		{
			name: "list_roles",
			description: "Custom roles (chức danh) of a workspace (Accountant, Team lead…): name, colour, the permissions they add " +
				"and memberIds holding them. A person's role on the org chart is the custom roles they hold.",
			schema: obj([]string{"workspaceId"}, ws(nil)),
			run:    endpoint(http.MethodGet, wsPath+"/roles", nil, 0, nil),
		},
		{
			name: "create_role",
			description: "Create a custom role (workspace holder only). Give permissions only when asked: they add to the " +
				"built-in role of everyone who holds it. Then assign it with set_member_roles.",
			schema: obj([]string{"workspaceId", "name"}, ws(map[string]any{
				"name":        sProp("Role name, up to 64 characters, unique in the workspace"),
				"description": sProp("What the role is"),
				"color":       hue,
				"permissions": arrProp("Permission keys it grants (see the permission matrix), usually none", map[string]any{"type": "string"}),
			})),
			run: endpoint(http.MethodPost, wsPath+"/roles", nil, 0, func(a args) (any, error) {
				body := a.fields(map[string]any{"permissions": []string{}}, "name", "description", "color")
				if a.has("permissions") {
					body["permissions"] = a.strs("permissions")
				}
				return body, nil
			}),
		},
		{
			name:        "update_role",
			description: "Rename, recolour or reorder a custom role, or change its permissions (holder only). Fields left out keep their value.",
			schema: obj([]string{"workspaceId", "roleId"}, ws(map[string]any{
				"roleId": sProp("Role ID"), "name": sProp("New name"), "description": sProp("New description"), "color": hue,
				"permissions": arrProp("Replaces the permission keys", map[string]any{"type": "string"}),
				"position":    iProp("Index in the role list"),
			})),
			run: endpoint(http.MethodPatch, wsPath+"/roles/{roleId}", nil, 0, func(a args) (any, error) {
				body := a.fields(map[string]any{}, "name", "description", "color", "position")
				if a.has("permissions") {
					body["permissions"] = a.strs("permissions")
				}
				return body, nil
			}),
		},
		{
			name:        "delete_role",
			description: "Delete a custom role (holder only); everyone holding it loses it. Destructive: confirm first.",
			schema:      obj([]string{"workspaceId", "roleId"}, ws(map[string]any{"roleId": sProp("Role ID")})),
			run:         endpoint(http.MethodDelete, wsPath+"/roles/{roleId}", nil, 0, nil),
			destructive: true,
		},
		{
			name: "set_member_roles",
			description: "Set the custom roles (chức danh) a member holds; replaces the whole list (pass the current ones too to add one). " +
				"Needs Manage members, and only roles whose permissions the caller holds.",
			schema: obj([]string{"workspaceId", "userId", "roleIds"}, ws(map[string]any{
				"userId":  sProp("Member user ID (list_members)"),
				"roleIds": arrProp("Role IDs the member should hold (empty = none)", map[string]any{"type": "string"}),
			})),
			run: endpoint(http.MethodPut, wsPath+"/members/{userId}/roles", nil, 0, func(a args) (any, error) {
				ids := a.strs("roleIds")
				if ids == nil {
					ids = []string{}
				}
				return map[string]any{"roleIds": ids}, nil
			}),
		},

		// ---- org chart ----
		{
			name: "get_org_chart",
			description: "The org chart (sơ đồ tổ chức, phòng ban, chức danh) as a flat list of cards ordered by parent and position: units (departments, teams) " +
				"and people, with each person's name and roles filled in. parentId null = top level.",
			schema: obj([]string{"workspaceId"}, ws(nil)),
			run:    getOrgChart,
		},
		{
			name:        "add_org_unit",
			description: "Add a department or team (phòng ban) to the org chart (sơ đồ tổ chức; needs Manage org & office).",
			schema: obj([]string{"workspaceId", "name"}, ws(map[string]any{
				"name":            sProp("Unit name"),
				"subtitle":        sProp("Short description"),
				"color":           hue,
				"parentId":        sProp("Card to put it under; leave out for the top level"),
				"position":        iProp("Index among the parent's children; leave out to add at the end"),
				"kpiControllerId": sProp("Member user ID who controls (reviews) the KPI sheets of people under this unit; leave out to inherit from the nearest unit above"),
				"kpiApproverId":   sProp("Member user ID who approves those KPI sheets; leave out to inherit"),
			})),
			run: endpoint(http.MethodPost, wsPath+"/org-chart/nodes", nil, 0, func(a args) (any, error) {
				body := a.fields(map[string]any{"kind": "unit", "title": a.str("subtitle"), "color": "blue"}, "name", "color", "parentId", "position", "kpiControllerId", "kpiApproverId")
				return body, nil
			}),
		},
		{
			name: "add_org_person",
			description: "Put a member (nhân sự) on the org chart (sơ đồ tổ chức; needs Manage org & office). A person appears once. Their role on the " +
				"chart is the custom roles they hold: use set_member_roles (create_role first if it does not exist).",
			schema: obj([]string{"workspaceId", "userId"}, ws(map[string]any{
				"userId":   sProp("Member user ID (list_members)"),
				"parentId": sProp("Card to put them under (their unit or manager); leave out for the top level"),
				"position": iProp("Index among the parent's children; leave out to add at the end"),
			})),
			run: endpoint(http.MethodPost, wsPath+"/org-chart/nodes", nil, 0, func(a args) (any, error) {
				return a.fields(map[string]any{"kind": "person", "name": "", "title": "", "color": ""}, "userId", "parentId", "position"), nil
			}),
		},
		{
			name: "update_org_node",
			description: "Edit or move an org chart card (sơ đồ tổ chức; needs Manage org & office). parentId \"\" moves it to the top level; " +
				"position puts it at that index among its siblings. A card cannot go under itself.",
			schema: obj([]string{"workspaceId", "nodeId"}, ws(map[string]any{
				"nodeId":          sProp("Card ID (get_org_chart)"),
				"name":            sProp("New unit name (units only)"),
				"subtitle":        sProp("New short description (units only)"),
				"color":           enumProp("Unit colour", append([]string{""}, hues...)...),
				"parentId":        sProp("New parent card ID, or \"\" for the top level"),
				"position":        iProp("Index among its siblings"),
				"kpiControllerId": sProp("Member user ID who controls (reviews) the KPI sheets of people under this unit (units only), or \"\" to inherit"),
				"kpiApproverId":   sProp("Member user ID who approves those KPI sheets (units only), or \"\" to inherit"),
			})),
			run: endpoint(http.MethodPatch, wsPath+"/org-chart/nodes/{nodeId}", nil, 0, func(a args) (any, error) {
				body := a.fields(map[string]any{}, "name", "color", "position")
				if a.has("subtitle") {
					body["title"] = a.str("subtitle")
				}
				for _, k := range []string{"parentId", "kpiControllerId", "kpiApproverId"} {
					if v, ok := a[k].(string); ok {
						body[k] = strings.TrimSpace(v)
					}
				}
				return body, nil
			}),
		},
		{
			name:        "delete_org_node",
			description: "Remove a card from the org chart; its children move up to its parent (needs Manage org & office). Destructive: confirm first.",
			schema:      obj([]string{"workspaceId", "nodeId"}, ws(map[string]any{"nodeId": sProp("Card ID")})),
			run:         endpoint(http.MethodDelete, wsPath+"/org-chart/nodes/{nodeId}", nil, 0, nil),
			destructive: true,
		},

		// ---- office map ----
		{
			name:        "get_office",
			description: "The office map (sơ đồ văn phòng, tầng, chỗ ngồi): buildings, floors (without layouts) and where every member sits.",
			schema:      obj([]string{"workspaceId"}, ws(nil)),
			run:         endpoint(http.MethodGet, wsPath+"/office", nil, 0, nil),
		},
		{
			name: "get_floor",
			description: "A floor (tầng, mặt bằng) with its layout (walls, rooms, desks, chairs… with id, type, centre x/y, size w/h, rotation, " +
				"label) and the people seated on it. Chairs are seats; a seat with itemId sits on that chair.",
			schema: obj([]string{"workspaceId", "floorId"}, ws(map[string]any{"floorId": sProp("Floor ID")})),
			run:    getFloor,
		},
		{
			name:        "create_building",
			description: "Add a building (toà nhà) to the office map (needs Manage org & office).",
			schema:      obj([]string{"workspaceId", "name"}, ws(map[string]any{"name": sProp("Building name")})),
			run: endpoint(http.MethodPost, wsPath+"/office/buildings", nil, 0, func(a args) (any, error) {
				return a.fields(map[string]any{}, "name"), nil
			}),
		},
		{
			name:        "update_building",
			description: "Rename or reorder a building (needs Manage org & office).",
			schema: obj([]string{"workspaceId", "buildingId"}, ws(map[string]any{
				"buildingId": sProp("Building ID"), "name": sProp("New name"), "position": iProp("Index in the building list"),
			})),
			run: endpoint(http.MethodPatch, wsPath+"/office/buildings/{buildingId}", nil, 0, func(a args) (any, error) {
				return a.fields(map[string]any{}, "name", "position"), nil
			}),
		},
		{
			name:        "delete_building",
			description: "Delete a building with all its floors and seats (needs Manage org & office). Destructive: confirm first.",
			schema:      obj([]string{"workspaceId", "buildingId"}, ws(map[string]any{"buildingId": sProp("Building ID")})),
			run:         endpoint(http.MethodDelete, wsPath+"/office/buildings/{buildingId}", nil, 0, nil),
			destructive: true,
		},
		{
			name: "create_floor",
			description: "Add a floor (tầng) to a building (needs Manage org & office). Size is in layout units (1 ≈ 1 cm), 200..20000, " +
				"default 1600×1000. copyFromId copies another floor's size and layout.",
			schema: obj([]string{"workspaceId", "buildingId", "name"}, ws(map[string]any{
				"buildingId": sProp("Building ID"), "name": sProp("Floor name, e.g. Tầng 3"),
				"width": iProp("Width"), "height": iProp("Height"), "copyFromId": sProp("Floor ID to copy"),
			})),
			run: endpoint(http.MethodPost, wsPath+"/office/floors", nil, 0, func(a args) (any, error) {
				return a.fields(map[string]any{}, "buildingId", "name", "width", "height", "copyFromId"), nil
			}),
		},
		{
			name:        "update_floor",
			description: "Rename, reorder or resize a floor (needs Manage org & office). To change furniture use edit_floor_layout.",
			schema: obj([]string{"workspaceId", "floorId"}, ws(map[string]any{
				"floorId": sProp("Floor ID"), "name": sProp("New name"), "position": iProp("Index among the building's floors"),
				"width": iProp("New width (200..20000)"), "height": iProp("New height (200..20000)"),
			})),
			run: changed(endpoint(http.MethodPatch, wsPath+"/office/floors/{floorId}", nil, 0, func(a args) (any, error) {
				return a.fields(map[string]any{}, "name", "position", "width", "height"), nil
			})),
		},
		{
			name: "edit_floor_layout",
			description: "Change a floor plan (mặt bằng, bàn ghế, phòng, nội thất; needs Manage org & office): add items, update items by id (only the fields given " +
				"change), remove items by id. Applied in that order to the current layout and saved in one step. " +
				"People on a removed chair stay where it was. Read get_floor first for ids and positions. Answers with the new ids and counts only.",
			schema: obj([]string{"workspaceId", "floorId"}, ws(map[string]any{
				"floorId": sProp("Floor ID"),
				"add":     arrProp("New items; each needs type, x, y, w, h", layoutItem),
				"update":  arrProp("Changes to existing items; each needs id", layoutItem),
				"remove":  arrProp("IDs of items to delete", map[string]any{"type": "string"}),
			})),
			run: editFloorLayout,
		},
		{
			name:        "delete_floor",
			description: "Delete a floor with its layout and seats (needs Manage org & office). Destructive: confirm first.",
			schema:      obj([]string{"workspaceId", "floorId"}, ws(map[string]any{"floorId": sProp("Floor ID")})),
			run:         endpoint(http.MethodDelete, wsPath+"/office/floors/{floorId}", nil, 0, nil),
			destructive: true,
		},
		{
			name: "set_seat",
			description: "Seat a member (chỗ ngồi) on a floor: on a chair (itemId of a chair from get_floor) or at a free spot (x, y). " +
				"Anyone may move themselves; seating others needs Manage org & office. A taken chair is refused.",
			schema: obj([]string{"workspaceId", "userId", "floorId"}, ws(map[string]any{
				"userId":  sProp("Member user ID (list_members, or whoami for yourself)"),
				"floorId": sProp("Floor ID"),
				"itemId":  sProp("Chair item ID; leave out to sit at x, y"),
				"x":       map[string]any{"type": "number", "description": "Spot X when no chair is given"},
				"y":       map[string]any{"type": "number", "description": "Spot Y when no chair is given"},
			})),
			run: changed(endpoint(http.MethodPut, wsPath+"/office/seats/{userId}", nil, 0, func(a args) (any, error) {
				if a.str("itemId") == "" && (!a.has("x") || !a.has("y")) {
					return nil, errors.New("give itemId (a chair) or both x and y")
				}
				return a.fields(map[string]any{"x": 0.0, "y": 0.0}, "floorId", "itemId", "x", "y"), nil
			})),
		},
		{
			name:        "remove_seat",
			description: "Take a member's seat away (themselves, or anyone with Manage org & office).",
			schema:      obj([]string{"workspaceId", "userId"}, ws(map[string]any{"userId": sProp("Member user ID")})),
			run:         endpoint(http.MethodDelete, wsPath+"/office/seats/{userId}", nil, 0, nil),
		},
	}
}

// getOrgChart returns the chart with each person's name, alias and role names, so a model can
// read it without joining members and roles itself.
func getOrgChart(c *caller, a args) (any, error) {
	ws, err := a.need("workspaceId")
	if err != nil {
		return nil, err
	}
	base := "/v1/workspaces/" + p(ws)
	raw, err := c.do(http.MethodGet, base+"/org-chart", nil, nil)
	if err != nil {
		return nil, err
	}
	var chart struct {
		Nodes []map[string]any `json:"nodes"`
	}
	if err := json.Unmarshal(raw, &chart); err != nil {
		return nil, err
	}
	rawRoles, err := c.do(http.MethodGet, base+"/roles", nil, nil)
	if err != nil {
		return nil, err
	}
	var roles []struct {
		ID        string   `json:"id"`
		Name      string   `json:"name"`
		MemberIDs []string `json:"memberIds"`
	}
	if err := json.Unmarshal(rawRoles, &roles); err != nil {
		return nil, err
	}
	held := map[string][]map[string]string{}
	for _, r := range roles {
		for _, uid := range r.MemberIDs {
			held[uid] = append(held[uid], map[string]string{"id": r.ID, "name": r.Name})
		}
	}
	type member struct {
		UserID    string `json:"userId"`
		UserName  string `json:"userName"`
		UserAlias string `json:"userAlias"`
	}
	people := map[string]member{}
	for page := 1; page <= 50; page++ {
		q := url.Values{"page": {strconv.Itoa(page)}, "limit": {"100"}}
		rawM, err := c.do(http.MethodGet, base+"/members", q, nil)
		if err != nil {
			return nil, err
		}
		var env struct {
			Items   []member `json:"items"`
			HasMore bool     `json:"hasMore"`
		}
		if err := json.Unmarshal(rawM, &env); err != nil {
			return nil, err
		}
		for _, m := range env.Items {
			people[m.UserID] = m
		}
		if !env.HasMore {
			break
		}
	}
	for _, n := range chart.Nodes {
		if n["kind"] == "person" {
			uid, _ := n["userId"].(string)
			if m, ok := people[uid]; ok {
				n["name"], n["alias"] = m.UserName, m.UserAlias
			}
			n["roles"] = held[uid]
			if n["roles"] == nil {
				n["roles"] = []any{}
			}
			delete(n, "title")
		} else {
			n["subtitle"] = n["title"]
			delete(n, "title")
		}
	}
	return chart, nil
}

// editFloorLayout applies add/update/remove to the current layout and saves it with one PATCH.
func editFloorLayout(c *caller, a args) (any, error) {
	ws, err := a.need("workspaceId")
	if err != nil {
		return nil, err
	}
	fid, err := a.need("floorId")
	if err != nil {
		return nil, err
	}
	path := "/v1/workspaces/" + p(ws) + "/office/floors/" + p(fid)
	raw, err := c.do(http.MethodGet, path, nil, nil)
	if err != nil {
		return nil, err
	}
	var floor struct {
		Layout []map[string]any `json:"layout"`
	}
	if err := json.Unmarshal(raw, &floor); err != nil {
		return nil, err
	}
	items := floor.Layout
	index := func(id string) int {
		for i, it := range items {
			if it["id"] == id {
				return i
			}
		}
		return -1
	}
	maps := func(k string) ([]map[string]any, error) {
		v, ok := a[k]
		if !ok || v == nil {
			return nil, nil
		}
		list, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("%s must be an array of items", k)
		}
		out := make([]map[string]any, 0, len(list))
		for _, x := range list {
			m, ok := x.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%s must be an array of items", k)
			}
			out = append(out, m)
		}
		return out, nil
	}
	add, err := maps("add")
	if err != nil {
		return nil, err
	}
	update, err := maps("update")
	if err != nil {
		return nil, err
	}
	remove := a.strs("remove")
	if len(add)+len(update)+len(remove) == 0 {
		return nil, errors.New("nothing to change: give add, update or remove")
	}
	for _, it := range add {
		if err := framePoints(it); err != nil {
			return nil, err
		}
		for _, k := range []string{"type", "x", "y", "w", "h"} {
			if _, ok := it[k]; !ok {
				return nil, fmt.Errorf("a new item needs %s", k)
			}
		}
		id, _ := it["id"].(string)
		if id = strings.TrimSpace(id); id == "" {
			id = newItemID()
		} else if index(id) >= 0 {
			return nil, fmt.Errorf("item id %q already exists", id)
		}
		it["id"] = id
		if _, ok := it["rotation"]; !ok {
			it["rotation"] = 0
		}
		items = append(items, it)
	}
	for _, ch := range update {
		id, _ := ch["id"].(string)
		i := index(id)
		if i < 0 {
			return nil, fmt.Errorf("no item with id %q on this floor", id)
		}
		if err := framePoints(ch); err != nil {
			return nil, err
		}
		if _, ok := ch["points"]; !ok {
			scalePoints(items[i], ch)
		}
		for k, v := range ch {
			items[i][k] = v
		}
	}
	for _, id := range remove {
		i := index(id)
		if i < 0 {
			return nil, fmt.Errorf("no item with id %q on this floor", id)
		}
		items = append(items[:i], items[i+1:]...)
	}
	if items == nil {
		items = []map[string]any{}
	}
	saved, err := c.do(http.MethodPatch, path, nil, map[string]any{"layout": items})
	if err != nil {
		return nil, err
	}
	out := newLayoutChange(saved, fid)
	out.add(add)
	out.UpdatedCount, out.RemovedCount = len(update), len(remove)
	return out, nil
}

func newItemID() string {
	b := make([]byte, 5)
	_, _ = rand.Read(b)
	return "m" + hex.EncodeToString(b)
}
