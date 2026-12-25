package org

import (
	"context"
	"strings"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/access"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/jackc/pgx/v5/pgtype"
)

// noNode is a valid UUID that matches no node (for "exclude nothing" in ShiftOrgSiblings).
var noNode = pgtype.UUID{Valid: true}

// GetChart returns the whole org chart to any member.
func (s *Service) GetChart(ctx context.Context, workspaceID, callerID string) (*OrgChartResponse, error) {
	c, err := s.caller(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	return s.chart(ctx, c.ws)
}

func (s *Service) chart(ctx context.Context, ws pgtype.UUID) (*OrgChartResponse, error) {
	nodes, err := s.repo.ListOrgNodes(ctx, ws)
	if err != nil {
		return nil, err
	}
	out := &OrgChartResponse{Nodes: make([]OrgNodeResponse, 0, len(nodes))}
	for _, n := range nodes {
		out.Nodes = append(out.Nodes, toOrgNodeResponse(n))
	}
	return out, nil
}

func cleanText(v string, max int, what string) (string, error) {
	v = strings.TrimSpace(v)
	if len([]rune(v)) > max {
		return "", invalid("%s tối đa %d ký tự", what, max)
	}
	return v, nil
}

// parent parses an optional parent ID ("" or nil = root) and checks it belongs to the workspace.
func (s *Service) parent(ctx context.Context, ws pgtype.UUID, raw *string) (pgtype.UUID, error) {
	if raw == nil || *raw == "" {
		return pgtype.UUID{}, nil
	}
	id, err := parseID(*raw, "parentId")
	if err != nil {
		return id, err
	}
	if _, err := s.repo.GetOrgNode(ctx, database.GetOrgNodeParams{ID: id, WorkspaceID: ws}); err != nil {
		if notFound(err) == ErrNotFound {
			return id, invalid("Thẻ cha không tồn tại")
		}
		return id, err
	}
	return id, nil
}

// kpiSigner parses an optional member ID ("" or nil = not set) of a unit's KPI signer.
func (s *Service) kpiSigner(ctx context.Context, ws pgtype.UUID, raw *string, field string) (pgtype.UUID, error) {
	if raw == nil || *raw == "" {
		return pgtype.UUID{}, nil
	}
	id, err := parseID(*raw, field)
	if err != nil {
		return id, err
	}
	ok, err := s.isMember(ctx, ws, id)
	if err != nil {
		return id, err
	}
	if !ok {
		return id, invalid("Người này không thuộc workspace")
	}
	return id, nil
}

// CreateNode adds a unit or a person to the chart. Needs org.manage.
func (s *Service) CreateNode(ctx context.Context, workspaceID, callerID string, req CreateOrgNodeRequest) (*OrgChartResponse, error) {
	c, err := s.require(ctx, workspaceID, callerID, access.OrgManage)
	if err != nil {
		return nil, err
	}
	arg := database.CreateOrgNodeParams{WorkspaceID: c.ws, Kind: req.Kind}
	if arg.Name, err = cleanText(req.Name, 128, "Tên"); err != nil {
		return nil, err
	}
	if arg.Title, err = cleanText(req.Title, 128, "Mô tả"); err != nil {
		return nil, err
	}
	if !validHue(req.Color, true) {
		return nil, invalid("Màu không hợp lệ")
	}
	arg.Color = req.Color
	switch req.Kind {
	case KindUnit:
		if arg.Name == "" {
			return nil, invalid("Tên phòng ban là bắt buộc")
		}
		if arg.KpiControllerID, err = s.kpiSigner(ctx, c.ws, req.KPIControllerID, "kpiControllerId"); err != nil {
			return nil, err
		}
		if arg.KpiApproverID, err = s.kpiSigner(ctx, c.ws, req.KPIApproverID, "kpiApproverId"); err != nil {
			return nil, err
		}
	case KindPerson:
		if req.UserID == nil {
			return nil, invalid("Cần chọn thành viên")
		}
		uid, err := parseID(*req.UserID, "userId")
		if err != nil {
			return nil, err
		}
		ok, err := s.isMember(ctx, c.ws, uid)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, invalid("Người này không thuộc workspace")
		}
		arg.UserID = uid
		// A person's role is the custom roles they hold, not text on the card.
		arg.Name, arg.Title = "", ""
	default:
		return nil, invalid("Loại thẻ phải là unit hoặc person")
	}
	if arg.ParentID, err = s.parent(ctx, c.ws, req.ParentID); err != nil {
		return nil, err
	}
	err = s.repo.ExecTx(ctx, func(tx Repository) error {
		if req.Position == nil {
			pos, err := tx.NextOrgPosition(ctx, database.NextOrgPositionParams{WorkspaceID: c.ws, ParentID: arg.ParentID})
			if err != nil {
				return err
			}
			arg.Position = pos
		} else {
			arg.Position = int32(max(0, *req.Position))
			if err := tx.ShiftOrgSiblings(ctx, database.ShiftOrgSiblingsParams{WorkspaceID: c.ws, ID: noNode, ParentID: arg.ParentID, Position: arg.Position}); err != nil {
				return err
			}
		}
		_, err := tx.CreateOrgNode(ctx, arg)
		return err
	})
	if isUniqueViolation(err) {
		return nil, ConflictError{Msg: "Người này đã có trên sơ đồ tổ chức"}
	}
	if err != nil {
		return nil, err
	}
	return s.chartChanged(ctx, c)
}

// UpdateNode edits or moves a card. Needs org.manage. A card cannot move under itself.
func (s *Service) UpdateNode(ctx context.Context, workspaceID, callerID, nodeID string, req UpdateOrgNodeRequest) (*OrgChartResponse, error) {
	c, err := s.require(ctx, workspaceID, callerID, access.OrgManage)
	if err != nil {
		return nil, err
	}
	id, err := parseID(nodeID, "nodeId")
	if err != nil {
		return nil, err
	}
	node, err := s.repo.GetOrgNode(ctx, database.GetOrgNodeParams{ID: id, WorkspaceID: c.ws})
	if err != nil {
		return nil, notFound(err)
	}
	arg := database.UpdateOrgNodeParams{
		ID: id, WorkspaceID: c.ws, ParentID: node.ParentID, Name: node.Name, Title: node.Title,
		Color: node.Color, Position: node.Position,
		KpiControllerID: node.KpiControllerID, KpiApproverID: node.KpiApproverID,
	}
	if req.KPIControllerID != nil && node.Kind == KindUnit {
		if arg.KpiControllerID, err = s.kpiSigner(ctx, c.ws, req.KPIControllerID, "kpiControllerId"); err != nil {
			return nil, err
		}
	}
	if req.KPIApproverID != nil && node.Kind == KindUnit {
		if arg.KpiApproverID, err = s.kpiSigner(ctx, c.ws, req.KPIApproverID, "kpiApproverId"); err != nil {
			return nil, err
		}
	}
	if req.Name != nil && node.Kind == KindUnit {
		if arg.Name, err = cleanText(*req.Name, 128, "Tên"); err != nil {
			return nil, err
		}
		if arg.Name == "" {
			return nil, invalid("Tên phòng ban là bắt buộc")
		}
	}
	if req.Title != nil && node.Kind == KindUnit {
		if arg.Title, err = cleanText(*req.Title, 128, "Mô tả"); err != nil {
			return nil, err
		}
	}
	if req.Color != nil {
		if !validHue(*req.Color, true) {
			return nil, invalid("Màu không hợp lệ")
		}
		arg.Color = *req.Color
	}
	moved := false
	if req.ParentID != nil {
		if arg.ParentID, err = s.parent(ctx, c.ws, req.ParentID); err != nil {
			return nil, err
		}
		if arg.ParentID != node.ParentID {
			moved = true
			if err := s.checkNoCycle(ctx, c.ws, id, arg.ParentID); err != nil {
				return nil, err
			}
		}
	}
	err = s.repo.ExecTx(ctx, func(tx Repository) error {
		switch {
		case req.Position != nil:
			arg.Position = int32(max(0, *req.Position))
			if err := tx.ShiftOrgSiblings(ctx, database.ShiftOrgSiblingsParams{WorkspaceID: c.ws, ID: id, ParentID: arg.ParentID, Position: arg.Position}); err != nil {
				return err
			}
		case moved:
			pos, err := tx.NextOrgPosition(ctx, database.NextOrgPositionParams{WorkspaceID: c.ws, ParentID: arg.ParentID})
			if err != nil {
				return err
			}
			arg.Position = pos
		}
		_, err := tx.UpdateOrgNode(ctx, arg)
		return err
	})
	if err != nil {
		return nil, notFound(err)
	}
	return s.chartChanged(ctx, c)
}

// checkNoCycle rejects moving node under one of its own descendants (or itself).
func (s *Service) checkNoCycle(ctx context.Context, ws, node, newParent pgtype.UUID) error {
	if !newParent.Valid {
		return nil
	}
	nodes, err := s.repo.ListOrgNodes(ctx, ws)
	if err != nil {
		return err
	}
	parentOf := map[pgtype.UUID]pgtype.UUID{}
	for _, n := range nodes {
		parentOf[n.ID] = n.ParentID
	}
	for cur, steps := newParent, 0; cur.Valid && steps <= len(nodes); cur, steps = parentOf[cur], steps+1 {
		if cur == node {
			return invalid("Không thể chuyển một thẻ vào bên dưới chính nó")
		}
	}
	return nil
}

// DeleteNode removes a card; its children move up to its parent. Needs org.manage.
func (s *Service) DeleteNode(ctx context.Context, workspaceID, callerID, nodeID string) (*OrgChartResponse, error) {
	c, err := s.require(ctx, workspaceID, callerID, access.OrgManage)
	if err != nil {
		return nil, err
	}
	id, err := parseID(nodeID, "nodeId")
	if err != nil {
		return nil, err
	}
	node, err := s.repo.GetOrgNode(ctx, database.GetOrgNodeParams{ID: id, WorkspaceID: c.ws})
	if err != nil {
		return nil, notFound(err)
	}
	err = s.repo.ExecTx(ctx, func(tx Repository) error {
		if err := tx.ReparentOrgChildren(ctx, database.ReparentOrgChildrenParams{WorkspaceID: c.ws, ParentID: id, NewParentID: node.ParentID}); err != nil {
			return err
		}
		_, err := tx.DeleteOrgNode(ctx, database.DeleteOrgNodeParams{ID: id, WorkspaceID: c.ws})
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.chartChanged(ctx, c)
}

func (s *Service) chartChanged(ctx context.Context, c caller) (*OrgChartResponse, error) {
	resp, err := s.chart(ctx, c.ws)
	if err != nil {
		return nil, err
	}
	s.broadcast(ctx, c.ws, "org.chart.updated", pgutil.UUIDToString(c.ws), c.idStr, nil)
	return resp, nil
}
