package org

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/access"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/jackc/pgx/v5/pgtype"
)

// ---- Custom roles ----

// RoleResponse is a custom role of the workspace and who holds it.
type RoleResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Color is one of the UI hues (blue, violet, pink, rose, orange, amber, green, teal, cyan).
	Color string `json:"color"`
	// Permissions the role adds to its members' built-in role.
	Permissions []string  `json:"permissions"`
	Position    int       `json:"position"`
	MemberIDs   []string  `json:"memberIds"`
	CreatedAt   time.Time `json:"createdAt" swaggertype:"string" format:"date-time"`
	UpdatedAt   time.Time `json:"updatedAt" swaggertype:"string" format:"date-time"`
}

// CreateRoleRequest creates a custom role.
type CreateRoleRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Color       string   `json:"color"`
	Permissions []string `json:"permissions"`
}

// UpdateRoleRequest changes a custom role; fields left out keep their value.
type UpdateRoleRequest struct {
	Name        *string   `json:"name,omitempty"`
	Description *string   `json:"description,omitempty"`
	Color       *string   `json:"color,omitempty"`
	Permissions *[]string `json:"permissions,omitempty"`
	Position    *int      `json:"position,omitempty"`
}

// SetMemberRolesRequest replaces the custom roles a member holds.
type SetMemberRolesRequest struct {
	RoleIDs []string `json:"roleIds"`
}

// MemberRolesResponse lists the custom roles a member holds.
type MemberRolesResponse struct {
	UserID  string   `json:"userId"`
	RoleIDs []string `json:"roleIds"`
}

// Hues are the colours a role, org unit or layout item may use ("" = default).
var Hues = []string{"blue", "violet", "pink", "rose", "orange", "amber", "green", "teal", "cyan"}

func validHue(c string, allowEmpty bool) bool {
	return (allowEmpty && c == "") || slices.Contains(Hues, c)
}

func toRoleResponse(r database.CustomRole, members []string) RoleResponse {
	if members == nil {
		members = []string{}
	}
	perms := r.Permissions
	if perms == nil {
		perms = []string{}
	}
	return RoleResponse{
		ID:          pgutil.UUIDToString(r.ID),
		Name:        r.Name,
		Description: r.Description,
		Color:       r.Color,
		Permissions: perms,
		Position:    int(r.Position),
		MemberIDs:   members,
		CreatedAt:   r.CreatedAt.Time,
		UpdatedAt:   r.UpdatedAt.Time,
	}
}

// normalizePermissions keeps known permissions, in display order, as strings.
func normalizePermissions(raw []string) ([]string, error) {
	for _, p := range raw {
		if !access.Permission(p).Valid() {
			return nil, invalid("Quyền %q không tồn tại", p)
		}
	}
	perms := access.Normalized(access.Strings(raw))
	out := make([]string, len(perms))
	for i, p := range perms {
		out[i] = string(p)
	}
	return out, nil
}

// ---- Org chart ----

// Node kinds of the org chart.
const (
	KindUnit   = "unit"
	KindPerson = "person"
)

// OrgNodeResponse is one card of the org chart: a unit (department, team) or a person.
type OrgNodeResponse struct {
	ID string `json:"id"`
	// ParentID is null for a root card.
	ParentID *string `json:"parentId"`
	// Kind is "unit" or "person".
	Kind string `json:"kind"`
	// Name of a unit (empty for a person: the UI shows the member's name).
	Name string `json:"name"`
	// Title is the subtitle of a unit; empty for a person (their roles are custom roles).
	Title string `json:"title"`
	// UserID is set for a person.
	UserID   *string `json:"userId"`
	Color    string  `json:"color"`
	Position int     `json:"position"`
	// KPIControllerID and KPIApproverID (units only) sign the KPI sheets of the people below this
	// unit, unless a nearer unit sets its own. Null = inherited.
	KPIControllerID *string `json:"kpiControllerId"`
	KPIApproverID   *string `json:"kpiApproverId"`
}

// OrgChartResponse is the whole tree as a flat list; children are ordered by position.
type OrgChartResponse struct {
	Nodes []OrgNodeResponse `json:"nodes"`
}

// CreateOrgNodeRequest adds a card. Position defaults to the end of the parent's children.
type CreateOrgNodeRequest struct {
	ParentID *string `json:"parentId,omitempty"`
	Kind     string  `json:"kind"`
	Name     string  `json:"name"`
	// Title is the subtitle of a unit; ignored for a person (assign custom roles instead).
	Title    string  `json:"title"`
	UserID   *string `json:"userId,omitempty"`
	Color    string  `json:"color"`
	Position *int    `json:"position,omitempty"`
	// KPIControllerID and KPIApproverID (units only) sign the KPI sheets of the people below this
	// unit, unless a nearer unit sets its own.
	KPIControllerID *string `json:"kpiControllerId,omitempty"`
	KPIApproverID   *string `json:"kpiApproverId,omitempty"`
}

// UpdateOrgNodeRequest edits or moves a card; fields left out keep their value. ParentID ""
// moves the card to the root; a position puts it at that index among its new siblings.
type UpdateOrgNodeRequest struct {
	ParentID *string `json:"parentId,omitempty"`
	Name     *string `json:"name,omitempty"`
	// Title is the subtitle of a unit; ignored for a person (assign custom roles instead).
	Title    *string `json:"title,omitempty"`
	Color    *string `json:"color,omitempty"`
	Position *int    `json:"position,omitempty"`
	// KPIControllerID and KPIApproverID (units only) sign the KPI sheets of the people below this
	// unit, unless a nearer unit sets its own. "" clears it.
	KPIControllerID *string `json:"kpiControllerId,omitempty"`
	KPIApproverID   *string `json:"kpiApproverId,omitempty"`
}

func uuidPtr(v pgtype.UUID) *string {
	if !v.Valid {
		return nil
	}
	s := pgutil.UUIDToString(v)
	return &s
}

func toOrgNodeResponse(n database.OrgNode) OrgNodeResponse {
	return OrgNodeResponse{
		ID:       pgutil.UUIDToString(n.ID),
		ParentID: uuidPtr(n.ParentID),
		Kind:     n.Kind,
		Name:     n.Name,
		Title:    n.Title,
		UserID:   uuidPtr(n.UserID),
		Color:    n.Color,
		Position: int(n.Position),

		KPIControllerID: uuidPtr(n.KpiControllerID),
		KPIApproverID:   uuidPtr(n.KpiApproverID),
	}
}

// ---- Office map ----

// BuildingResponse is a building of the office.
type BuildingResponse struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

// FloorResponse is a floor without its layout.
type FloorResponse struct {
	ID         string `json:"id"`
	BuildingID string `json:"buildingId"`
	Name       string `json:"name"`
	Position   int    `json:"position"`
	// Width and Height of the floor canvas, in layout units (1 unit ≈ 1 cm at 100%).
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	UpdatedAt time.Time `json:"updatedAt" swaggertype:"string" format:"date-time"`
}

// SeatResponse is where a member sits.
type SeatResponse struct {
	UserID  string  `json:"userId"`
	FloorID string  `json:"floorId"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	// ItemID is the chair the member sits on, or null for a free spot.
	ItemID    *string   `json:"itemId"`
	UpdatedAt time.Time `json:"updatedAt" swaggertype:"string" format:"date-time"`
}

// OfficeResponse lists buildings, floors (without layouts) and every seat of the workspace.
type OfficeResponse struct {
	Buildings []BuildingResponse `json:"buildings"`
	Floors    []FloorResponse    `json:"floors"`
	Seats     []SeatResponse     `json:"seats"`
}

// LayoutPoint is a corner of a room or zone.
type LayoutPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// LayoutItem is one piece of a floor plan: furniture, a wall, a room, a label...
type LayoutItem struct {
	ID string `json:"id"`
	// Type is one of LayoutTypes.
	Type string `json:"type"`
	// X, Y is the centre of the item; W, H its size; Rotation in degrees, clockwise.
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	Rotation float64 `json:"rotation"`
	// Points are the corners of a room or zone that is not a rectangle, in order around it. They are
	// in the item's own frame (from its centre, before rotation) and always span exactly W × H.
	Points []LayoutPoint `json:"points,omitempty"`
	Label  string        `json:"label,omitempty"`
	Color  string        `json:"color,omitempty"`
	// Z orders items that overlap (higher is drawn on top).
	Z int `json:"z,omitempty"`
	// Locked items cannot be moved by dragging.
	Locked bool `json:"locked,omitempty"`
}

// FloorDetailResponse is a floor with its layout and the people seated on it.
type FloorDetailResponse struct {
	ID         string         `json:"id"`
	BuildingID string         `json:"buildingId"`
	Name       string         `json:"name"`
	Position   int            `json:"position"`
	Width      int            `json:"width"`
	Height     int            `json:"height"`
	UpdatedAt  time.Time      `json:"updatedAt" swaggertype:"string" format:"date-time"`
	Layout     []LayoutItem   `json:"layout"`
	Seats      []SeatResponse `json:"seats"`
}

// CreateBuildingRequest adds a building.
type CreateBuildingRequest struct {
	Name string `json:"name"`
}

// UpdateBuildingRequest renames or reorders a building.
type UpdateBuildingRequest struct {
	Name     *string `json:"name,omitempty"`
	Position *int    `json:"position,omitempty"`
}

// CreateFloorRequest adds a floor to a building. A floor copied from another (CopyFromID) gets
// its size and layout.
type CreateFloorRequest struct {
	BuildingID string  `json:"buildingId"`
	Name       string  `json:"name"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	CopyFromID *string `json:"copyFromId,omitempty"`
}

// UpdateFloorRequest changes a floor; fields left out keep their value. Layout replaces the
// whole layout; seats on chairs that are gone stay where they were, without the chair.
type UpdateFloorRequest struct {
	Name     *string       `json:"name,omitempty"`
	Position *int          `json:"position,omitempty"`
	Width    *int          `json:"width,omitempty"`
	Height   *int          `json:"height,omitempty"`
	Layout   *[]LayoutItem `json:"layout,omitempty"`
}

// SetSeatRequest puts a member at a spot of a floor, or on a chair (ItemID).
type SetSeatRequest struct {
	FloorID string  `json:"floorId"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	ItemID  *string `json:"itemId,omitempty"`
}

// LayoutTypes are the kinds of items a floor plan may hold. Chairs are seats: an
// avatar dropped near one snaps onto it.
var LayoutTypes = []string{
	"wall", "room", "zone", "door", "window", "column", "stairs", "elevator",
	"desk", "desk_l", "table_rect", "table_round", "chair", "sofa",
	"cabinet", "shelf", "locker", "bed", "plant", "printer", "tv", "whiteboard", "fridge", "server",
	"restroom", "kitchen", "label",
}

// SeatTypes are the layout types people can sit on.
var SeatTypes = []string{"chair"}

const (
	maxLayoutItems = 3000
	minFloorSize   = 200
	maxFloorSize   = 20000
	maxRoles       = 100
	maxOrgNodes    = 5000
)

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

const maxLayoutPoints = 60

// fitPoints checks the corners of an item and makes its box the one they span: X, Y moves to the
// middle of the shape and W, H becomes its size, without the shape moving on the floor.
func fitPoints(it *LayoutItem) error {
	if len(it.Points) == 0 {
		it.Points = nil
		return nil
	}
	if it.Type != "room" && it.Type != "zone" {
		return invalid("Chỉ phòng và khu vực mới có hình đa giác (đồ vật %q)", it.ID)
	}
	if len(it.Points) < 3 || len(it.Points) > maxLayoutPoints {
		return invalid("Hình của %q phải có từ 3 đến %d góc", it.ID, maxLayoutPoints)
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	area := 0.0
	for i, p := range it.Points {
		if !finite(p.X, p.Y) || math.Abs(p.X) > 2*float64(maxFloorSize) || math.Abs(p.Y) > 2*float64(maxFloorSize) {
			return invalid("Toạ độ góc của %q không hợp lệ", it.ID)
		}
		minX, maxX = min(minX, p.X), max(maxX, p.X)
		minY, maxY = min(minY, p.Y), max(maxY, p.Y)
		q := it.Points[(i+1)%len(it.Points)]
		area += p.X*q.Y - q.X*p.Y
	}
	if math.Abs(area) < 2 {
		return invalid("Các góc của %q không tạo thành hình", it.ID)
	}
	cx, cy := (minX+maxX)/2, (minY+maxY)/2
	pts := make([]LayoutPoint, len(it.Points))
	for i, p := range it.Points {
		pts[i] = LayoutPoint{X: round2(p.X - cx), Y: round2(p.Y - cy)}
	}
	sin, cos := math.Sincos(it.Rotation * math.Pi / 180)
	it.X, it.Y = round2(it.X+cx*cos-cy*sin), round2(it.Y+cx*sin+cy*cos)
	it.W, it.H = round2(maxX-minX), round2(maxY-minY)
	it.Points = pts
	return nil
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// validateLayout checks a layout sent by a client.
func validateLayout(items []LayoutItem, width, height int) ([]LayoutItem, error) {
	if len(items) > maxLayoutItems {
		return nil, invalid("Một tầng có tối đa %d đồ vật", maxLayoutItems)
	}
	seen := map[string]bool{}
	out := make([]LayoutItem, 0, len(items))
	for _, it := range items {
		it.ID = strings.TrimSpace(it.ID)
		if it.ID == "" || len(it.ID) > 64 || seen[it.ID] {
			return nil, invalid("Mã đồ vật %q không hợp lệ hoặc bị trùng", it.ID)
		}
		seen[it.ID] = true
		if !slices.Contains(LayoutTypes, it.Type) {
			return nil, invalid("Loại đồ vật %q không tồn tại", it.Type)
		}
		if !finite(it.X, it.Y, it.W, it.H, it.Rotation) {
			return nil, invalid("Toạ độ đồ vật %q không hợp lệ", it.ID)
		}
		if err := fitPoints(&it); err != nil {
			return nil, err
		}
		if it.W <= 0 || it.H <= 0 || it.W > float64(maxFloorSize) || it.H > float64(maxFloorSize) {
			return nil, invalid("Kích thước đồ vật %q không hợp lệ", it.ID)
		}
		if it.X < -float64(width) || it.X > 2*float64(width) || it.Y < -float64(height) || it.Y > 2*float64(height) {
			return nil, invalid("Đồ vật %q nằm quá xa mặt bằng", it.ID)
		}
		it.Rotation = math.Mod(it.Rotation, 360)
		it.Label = strings.TrimSpace(it.Label)
		if len([]rune(it.Label)) > 120 {
			return nil, invalid("Nhãn của đồ vật %q quá dài", it.ID)
		}
		if !validHue(it.Color, true) {
			return nil, invalid("Màu của đồ vật %q không hợp lệ", it.ID)
		}
		out = append(out, it)
	}
	return out, nil
}

func validFloorSize(w, h int) bool {
	return w >= minFloorSize && h >= minFloorSize && w <= maxFloorSize && h <= maxFloorSize
}

func parseLayout(raw []byte) []LayoutItem {
	items := []LayoutItem{}
	if len(raw) == 0 {
		return items
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return []LayoutItem{}
	}
	return items
}

func toBuildingResponse(b database.OfficeBuilding) BuildingResponse {
	return BuildingResponse{ID: pgutil.UUIDToString(b.ID), Name: b.Name, Position: int(b.Position)}
}

func toFloorListResponse(f database.ListOfficeFloorsRow) FloorResponse {
	return FloorResponse{
		ID: pgutil.UUIDToString(f.ID), BuildingID: pgutil.UUIDToString(f.BuildingID), Name: f.Name,
		Position: int(f.Position), Width: int(f.Width), Height: int(f.Height), UpdatedAt: f.UpdatedAt.Time,
	}
}

func toFloorDetailResponse(f database.OfficeFloor, seats []database.OfficeSeat) FloorDetailResponse {
	return FloorDetailResponse{
		ID: pgutil.UUIDToString(f.ID), BuildingID: pgutil.UUIDToString(f.BuildingID), Name: f.Name,
		Position: int(f.Position), Width: int(f.Width), Height: int(f.Height), UpdatedAt: f.UpdatedAt.Time,
		Layout: parseLayout(f.Layout), Seats: toSeatResponses(seats),
	}
}

func toSeatResponse(s database.OfficeSeat) SeatResponse {
	return SeatResponse{
		UserID: pgutil.UUIDToString(s.UserID), FloorID: pgutil.UUIDToString(s.FloorID),
		X: s.X, Y: s.Y, ItemID: pgutil.TextPtr(s.ItemID), UpdatedAt: s.UpdatedAt.Time,
	}
}

func toSeatResponses(seats []database.OfficeSeat) []SeatResponse {
	out := make([]SeatResponse, 0, len(seats))
	for _, s := range seats {
		out = append(out, toSeatResponse(s))
	}
	return out
}
