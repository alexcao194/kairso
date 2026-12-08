package org

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/access"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	defaultFloorWidth  = 1600
	defaultFloorHeight = 1000
)

// GetOffice lists buildings, floors and seats to any member.
func (s *Service) GetOffice(ctx context.Context, workspaceID, callerID string) (*OfficeResponse, error) {
	c, err := s.caller(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	buildings, err := s.repo.ListOfficeBuildings(ctx, c.ws)
	if err != nil {
		return nil, err
	}
	floors, err := s.repo.ListOfficeFloors(ctx, c.ws)
	if err != nil {
		return nil, err
	}
	seats, err := s.repo.ListOfficeSeats(ctx, c.ws)
	if err != nil {
		return nil, err
	}
	resp := &OfficeResponse{Buildings: make([]BuildingResponse, 0, len(buildings)), Floors: make([]FloorResponse, 0, len(floors)), Seats: toSeatResponses(seats)}
	for _, b := range buildings {
		resp.Buildings = append(resp.Buildings, toBuildingResponse(b))
	}
	for _, f := range floors {
		resp.Floors = append(resp.Floors, toFloorListResponse(f))
	}
	return resp, nil
}

// GetFloor returns a floor with its layout and seats to any member.
func (s *Service) GetFloor(ctx context.Context, workspaceID, callerID, floorID string) (*FloorDetailResponse, error) {
	c, err := s.caller(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	id, err := parseID(floorID, "floorId")
	if err != nil {
		return nil, err
	}
	return s.floorDetail(ctx, c.ws, id)
}

func (s *Service) floorDetail(ctx context.Context, ws, id pgtype.UUID) (*FloorDetailResponse, error) {
	f, err := s.repo.GetOfficeFloor(ctx, database.GetOfficeFloorParams{ID: id, WorkspaceID: ws})
	if err != nil {
		return nil, notFound(err)
	}
	seats, err := s.repo.ListFloorSeats(ctx, id)
	if err != nil {
		return nil, err
	}
	resp := toFloorDetailResponse(f, seats)
	return &resp, nil
}

func cleanName(v, what string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", invalid("%s là bắt buộc", what)
	}
	if len([]rune(v)) > 128 {
		return "", invalid("%s tối đa 128 ký tự", what)
	}
	return v, nil
}

func (s *Service) officeChanged(ctx context.Context, c caller, entityID string) {
	s.broadcast(ctx, c.ws, "office.updated", entityID, c.idStr, nil)
}

// CreateBuilding adds a building. Needs org.manage.
func (s *Service) CreateBuilding(ctx context.Context, workspaceID, callerID string, req CreateBuildingRequest) (*BuildingResponse, error) {
	c, err := s.require(ctx, workspaceID, callerID, access.OrgManage)
	if err != nil {
		return nil, err
	}
	name, err := cleanName(req.Name, "Tên toà nhà")
	if err != nil {
		return nil, err
	}
	b, err := s.repo.CreateOfficeBuilding(ctx, database.CreateOfficeBuildingParams{WorkspaceID: c.ws, Name: name})
	if err != nil {
		return nil, err
	}
	resp := toBuildingResponse(b)
	s.officeChanged(ctx, c, resp.ID)
	return &resp, nil
}

// UpdateBuilding renames or reorders a building. Needs org.manage.
func (s *Service) UpdateBuilding(ctx context.Context, workspaceID, callerID, buildingID string, req UpdateBuildingRequest) (*BuildingResponse, error) {
	c, err := s.require(ctx, workspaceID, callerID, access.OrgManage)
	if err != nil {
		return nil, err
	}
	id, err := parseID(buildingID, "buildingId")
	if err != nil {
		return nil, err
	}
	b, err := s.repo.GetOfficeBuilding(ctx, database.GetOfficeBuildingParams{ID: id, WorkspaceID: c.ws})
	if err != nil {
		return nil, notFound(err)
	}
	arg := database.UpdateOfficeBuildingParams{ID: id, WorkspaceID: c.ws, Name: b.Name, Position: b.Position}
	if req.Name != nil {
		if arg.Name, err = cleanName(*req.Name, "Tên toà nhà"); err != nil {
			return nil, err
		}
	}
	if req.Position != nil {
		arg.Position = int32(max(0, *req.Position))
	}
	b, err = s.repo.UpdateOfficeBuilding(ctx, arg)
	if err != nil {
		return nil, notFound(err)
	}
	resp := toBuildingResponse(b)
	s.officeChanged(ctx, c, resp.ID)
	return &resp, nil
}

// DeleteBuilding removes a building with its floors; people seated there become unseated.
func (s *Service) DeleteBuilding(ctx context.Context, workspaceID, callerID, buildingID string) error {
	c, err := s.require(ctx, workspaceID, callerID, access.OrgManage)
	if err != nil {
		return err
	}
	id, err := parseID(buildingID, "buildingId")
	if err != nil {
		return err
	}
	n, err := s.repo.DeleteOfficeBuilding(ctx, database.DeleteOfficeBuildingParams{ID: id, WorkspaceID: c.ws})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	s.officeChanged(ctx, c, buildingID)
	return nil
}

// CreateFloor adds a floor to a building, empty or as a copy of another floor's layout.
func (s *Service) CreateFloor(ctx context.Context, workspaceID, callerID string, req CreateFloorRequest) (*FloorDetailResponse, error) {
	c, err := s.require(ctx, workspaceID, callerID, access.OrgManage)
	if err != nil {
		return nil, err
	}
	bid, err := parseID(req.BuildingID, "buildingId")
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.GetOfficeBuilding(ctx, database.GetOfficeBuildingParams{ID: bid, WorkspaceID: c.ws}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, invalid("Toà nhà không tồn tại")
		}
		return nil, err
	}
	name, err := cleanName(req.Name, "Tên tầng")
	if err != nil {
		return nil, err
	}
	arg := database.CreateOfficeFloorParams{WorkspaceID: c.ws, BuildingID: bid, Name: name, Width: defaultFloorWidth, Height: defaultFloorHeight, Layout: []byte("[]")}
	if req.CopyFromID != nil && *req.CopyFromID != "" {
		src, err := parseID(*req.CopyFromID, "copyFromId")
		if err != nil {
			return nil, err
		}
		f, err := s.repo.GetOfficeFloor(ctx, database.GetOfficeFloorParams{ID: src, WorkspaceID: c.ws})
		if err != nil {
			return nil, notFound(err)
		}
		arg.Width, arg.Height, arg.Layout = f.Width, f.Height, f.Layout
	}
	if req.Width != 0 || req.Height != 0 {
		if !validFloorSize(req.Width, req.Height) {
			return nil, invalid("Kích thước tầng phải từ %d đến %d", minFloorSize, maxFloorSize)
		}
		arg.Width, arg.Height = int32(req.Width), int32(req.Height)
	}
	f, err := s.repo.CreateOfficeFloor(ctx, arg)
	if err != nil {
		return nil, err
	}
	resp := toFloorDetailResponse(f, nil)
	s.officeChanged(ctx, c, resp.ID)
	return &resp, nil
}

// seatItemIDs are the IDs of the items people can sit on.
func seatItemIDs(items []LayoutItem) []string {
	ids := []string{}
	for _, it := range items {
		if slices.Contains(SeatTypes, it.Type) {
			ids = append(ids, it.ID)
		}
	}
	return ids
}

// UpdateFloor renames, resizes or re-lays-out a floor. Needs org.manage.
func (s *Service) UpdateFloor(ctx context.Context, workspaceID, callerID, floorID string, req UpdateFloorRequest) (*FloorDetailResponse, error) {
	c, err := s.require(ctx, workspaceID, callerID, access.OrgManage)
	if err != nil {
		return nil, err
	}
	id, err := parseID(floorID, "floorId")
	if err != nil {
		return nil, err
	}
	f, err := s.repo.GetOfficeFloor(ctx, database.GetOfficeFloorParams{ID: id, WorkspaceID: c.ws})
	if err != nil {
		return nil, notFound(err)
	}
	arg := database.UpdateOfficeFloorParams{ID: id, WorkspaceID: c.ws, Name: f.Name, Position: f.Position, Width: f.Width, Height: f.Height, Layout: f.Layout}
	if req.Name != nil {
		if arg.Name, err = cleanName(*req.Name, "Tên tầng"); err != nil {
			return nil, err
		}
	}
	if req.Position != nil {
		arg.Position = int32(max(0, *req.Position))
	}
	if req.Width != nil || req.Height != nil {
		w, h := int(f.Width), int(f.Height)
		if req.Width != nil {
			w = *req.Width
		}
		if req.Height != nil {
			h = *req.Height
		}
		if !validFloorSize(w, h) {
			return nil, invalid("Kích thước tầng phải từ %d đến %d", minFloorSize, maxFloorSize)
		}
		arg.Width, arg.Height = int32(w), int32(h)
	}
	var seatIDs []string
	var chairs []LayoutItem
	if req.Layout != nil {
		items, err := validateLayout(*req.Layout, int(arg.Width), int(arg.Height))
		if err != nil {
			return nil, err
		}
		if arg.Layout, err = json.Marshal(items); err != nil {
			return nil, err
		}
		seatIDs = seatItemIDs(items)
		for _, it := range items {
			if slices.Contains(SeatTypes, it.Type) {
				chairs = append(chairs, it)
			}
		}
	}
	err = s.repo.ExecTx(ctx, func(tx Repository) error {
		if _, err := tx.UpdateOfficeFloor(ctx, arg); err != nil {
			return err
		}
		if req.Layout == nil {
			return nil
		}
		if err := tx.DetachOfficeSeatsFromItems(ctx, database.DetachOfficeSeatsFromItemsParams{FloorID: id, ItemIds: seatIDs}); err != nil {
			return err
		}
		for _, c := range chairs {
			arg := database.MoveOfficeSeatsToItemParams{FloorID: id, ItemID: pgtype.Text{String: c.ID, Valid: true}, X: c.X, Y: c.Y}
			if err := tx.MoveOfficeSeatsToItem(ctx, arg); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, notFound(err)
	}
	resp, err := s.floorDetail(ctx, c.ws, id)
	if err != nil {
		return nil, err
	}
	s.officeChanged(ctx, c, floorID)
	return resp, nil
}

// DeleteFloor removes a floor; people seated there become unseated.
func (s *Service) DeleteFloor(ctx context.Context, workspaceID, callerID, floorID string) error {
	c, err := s.require(ctx, workspaceID, callerID, access.OrgManage)
	if err != nil {
		return err
	}
	id, err := parseID(floorID, "floorId")
	if err != nil {
		return err
	}
	n, err := s.repo.DeleteOfficeFloor(ctx, database.DeleteOfficeFloorParams{ID: id, WorkspaceID: c.ws})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	s.officeChanged(ctx, c, floorID)
	return nil
}

// canSeat: anyone may move themselves; org.manage moves anyone.
func canSeat(c caller, target pgtype.UUID) bool {
	return target == c.id || c.grant.Can(access.OrgManage)
}

// SetSeat puts a member on a floor, at a free spot or on a chair. On a chair the position is
// the chair's centre. A chair holds one person.
func (s *Service) SetSeat(ctx context.Context, workspaceID, callerID, userID string, req SetSeatRequest) (*SeatResponse, error) {
	c, err := s.caller(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	target, err := parseID(userID, "userId")
	if err != nil {
		return nil, err
	}
	if !canSeat(c, target) {
		return nil, ErrForbidden
	}
	ok, err := s.isMember(ctx, c.ws, target)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	fid, err := parseID(req.FloorID, "floorId")
	if err != nil {
		return nil, err
	}
	f, err := s.repo.GetOfficeFloor(ctx, database.GetOfficeFloorParams{ID: fid, WorkspaceID: c.ws})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, invalid("Tầng không tồn tại")
		}
		return nil, err
	}
	if !finite(req.X, req.Y) || req.X < 0 || req.Y < 0 || req.X > float64(f.Width) || req.Y > float64(f.Height) {
		return nil, invalid("Vị trí nằm ngoài mặt bằng")
	}
	arg := database.UpsertOfficeSeatParams{WorkspaceID: c.ws, UserID: target, FloorID: fid, X: req.X, Y: req.Y}
	if req.ItemID != nil && *req.ItemID != "" {
		var chair *LayoutItem
		for _, it := range parseLayout(f.Layout) {
			if it.ID == *req.ItemID {
				chair = &it
				break
			}
		}
		if chair == nil || !slices.Contains(SeatTypes, chair.Type) {
			return nil, invalid("Chỗ ngồi không tồn tại")
		}
		who, err := s.repo.GetSeatOnItem(ctx, database.GetSeatOnItemParams{FloorID: fid, ItemID: pgtype.Text{String: chair.ID, Valid: true}})
		if err == nil && who != target {
			return nil, ConflictError{Msg: "Chỗ này đã có người ngồi"}
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		arg.ItemID = pgtype.Text{String: chair.ID, Valid: true}
		arg.X, arg.Y = chair.X, chair.Y
	}
	seat, err := s.repo.UpsertOfficeSeat(ctx, arg)
	if isUniqueViolation(err) {
		return nil, ConflictError{Msg: "Chỗ này đã có người ngồi"}
	}
	if err != nil {
		return nil, err
	}
	resp := toSeatResponse(seat)
	s.broadcast(ctx, c.ws, "office.seat.updated", userID, callerID, resp)
	return &resp, nil
}

// DeleteSeat takes a member off the office map.
func (s *Service) DeleteSeat(ctx context.Context, workspaceID, callerID, userID string) error {
	c, err := s.caller(ctx, workspaceID, callerID)
	if err != nil {
		return err
	}
	target, err := parseID(userID, "userId")
	if err != nil {
		return err
	}
	if !canSeat(c, target) {
		return ErrForbidden
	}
	if _, err := s.repo.DeleteOfficeSeat(ctx, database.DeleteOfficeSeatParams{WorkspaceID: c.ws, UserID: target}); err != nil {
		return err
	}
	s.broadcast(ctx, c.ws, "office.seat.removed", userID, callerID, nil)
	return nil
}
