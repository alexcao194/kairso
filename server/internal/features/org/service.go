// Package org holds the people structure of a workspace: custom roles (named roles that add
// permissions on top of holder/admin/member, many per member), the org chart (a tree of units
// and people) and the office map (buildings, floors with a furniture layout, and seats).
package org

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/alexcao194/kairso/internal/api/rest/middleware"
	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/access"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/alexcao194/kairso/pkg/realtime"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrForbidden = errors.New("Bạn không có quyền thực hiện thao tác này")
	ErrNotFound  = errors.New("Không tìm thấy")
)

// ValidationError is a bad request from the client.
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

// ConflictError is a request that clashes with existing data (duplicate name, taken chair...).
type ConflictError struct{ Msg string }

func (e ConflictError) Error() string { return e.Msg }

func invalid(format string, a ...any) error { return ValidationError{Msg: fmt.Sprintf(format, a...)} }

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

type Service struct {
	repo     Repository
	realtime realtime.Broadcaster
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

func (s *Service) SetRealtime(b realtime.Broadcaster) { s.realtime = b }

func (s *Service) broadcast(ctx context.Context, ws pgtype.UUID, eventType, entityID, actorID string, entity any) {
	if s.realtime == nil {
		return
	}
	s.realtime.Broadcast(realtime.Event{
		Type:        eventType,
		WorkspaceID: pgutil.UUIDToString(ws),
		EntityID:    entityID,
		ActorID:     actorID,
		ActorConnID: middleware.GetConnIDFromContext(ctx),
		Entity:      entity,
	})
}

func parseID(v, what string) (pgtype.UUID, error) {
	id, err := pgutil.ParseUUID(v)
	if err != nil {
		return id, invalid("%s không hợp lệ", what)
	}
	return id, nil
}

// caller resolves the workspace and the caller's grant; a non-member gets ErrNotFound.
type caller struct {
	ws    pgtype.UUID
	id    pgtype.UUID
	idStr string
	grant access.Grant
}

func (s *Service) caller(ctx context.Context, workspaceID, callerID string) (caller, error) {
	ws, err := parseID(workspaceID, "workspaceId")
	if err != nil {
		return caller{}, err
	}
	uid, err := parseID(callerID, "userId")
	if err != nil {
		return caller{}, err
	}
	g, err := s.repo.Access(ctx, ws, uid)
	if err != nil {
		return caller{}, err
	}
	if !g.IsMember() {
		return caller{}, ErrNotFound
	}
	return caller{ws: ws, id: uid, idStr: callerID, grant: g}, nil
}

// require is caller plus a permission check.
func (s *Service) require(ctx context.Context, workspaceID, callerID string, p access.Permission) (caller, error) {
	c, err := s.caller(ctx, workspaceID, callerID)
	if err != nil {
		return c, err
	}
	if !c.grant.Can(p) {
		return c, ErrForbidden
	}
	return c, nil
}

func (s *Service) isMember(ctx context.Context, ws, user pgtype.UUID) (bool, error) {
	return s.repo.IsWorkspaceMember(ctx, database.IsWorkspaceMemberParams{WorkspaceID: ws, UserID: user})
}

// ---- Custom roles ----

// ListRoles returns the workspace's custom roles with their members, to any member.
func (s *Service) ListRoles(ctx context.Context, workspaceID, callerID string) ([]RoleResponse, error) {
	c, err := s.caller(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	return s.listRoles(ctx, s.repo, c.ws)
}

func (s *Service) listRoles(ctx context.Context, repo Repository, ws pgtype.UUID) ([]RoleResponse, error) {
	roles, err := repo.ListCustomRoles(ctx, ws)
	if err != nil {
		return nil, err
	}
	assignments, err := repo.ListCustomRoleAssignments(ctx, ws)
	if err != nil {
		return nil, err
	}
	members := map[string][]string{}
	for _, a := range assignments {
		rid := pgutil.UUIDToString(a.RoleID)
		members[rid] = append(members[rid], pgutil.UUIDToString(a.UserID))
	}
	out := make([]RoleResponse, 0, len(roles))
	for _, r := range roles {
		out = append(out, toRoleResponse(r, members[pgutil.UUIDToString(r.ID)]))
	}
	return out, nil
}

func (s *Service) roleResponse(ctx context.Context, ws pgtype.UUID, id string) (*RoleResponse, error) {
	roles, err := s.listRoles(ctx, s.repo, ws)
	if err != nil {
		return nil, err
	}
	for _, r := range roles {
		if r.ID == id {
			return &r, nil
		}
	}
	return nil, ErrNotFound
}

func cleanRoleName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", invalid("Tên vai trò là bắt buộc")
	}
	if len([]rune(name)) > 64 {
		return "", invalid("Tên vai trò tối đa 64 ký tự")
	}
	return name, nil
}

// CreateRole adds a custom role. Holder only: roles carry permissions, like the matrix.
func (s *Service) CreateRole(ctx context.Context, workspaceID, callerID string, req CreateRoleRequest) (*RoleResponse, error) {
	c, err := s.caller(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	if !c.grant.IsHolder() {
		return nil, ErrForbidden
	}
	name, err := cleanRoleName(req.Name)
	if err != nil {
		return nil, err
	}
	if req.Color == "" {
		req.Color = "blue"
	}
	if !validHue(req.Color, false) {
		return nil, invalid("Màu không hợp lệ")
	}
	perms, err := normalizePermissions(req.Permissions)
	if err != nil {
		return nil, err
	}
	n, err := s.repo.CountCustomRoles(ctx, c.ws)
	if err != nil {
		return nil, err
	}
	if n >= maxRoles {
		return nil, invalid("Mỗi workspace có tối đa %d vai trò", maxRoles)
	}
	role, err := s.repo.CreateCustomRole(ctx, database.CreateCustomRoleParams{
		WorkspaceID: c.ws, Name: name, Description: strings.TrimSpace(req.Description), Color: req.Color, Permissions: perms,
	})
	if isUniqueViolation(err) {
		return nil, ConflictError{Msg: "Đã có vai trò cùng tên"}
	}
	if err != nil {
		return nil, err
	}
	resp := toRoleResponse(role, nil)
	s.broadcast(ctx, c.ws, "org.role.created", resp.ID, callerID, resp)
	return &resp, nil
}

// UpdateRole edits a custom role. Holder only.
func (s *Service) UpdateRole(ctx context.Context, workspaceID, callerID, roleID string, req UpdateRoleRequest) (*RoleResponse, error) {
	c, err := s.caller(ctx, workspaceID, callerID)
	if err != nil {
		return nil, err
	}
	if !c.grant.IsHolder() {
		return nil, ErrForbidden
	}
	rid, err := parseID(roleID, "roleId")
	if err != nil {
		return nil, err
	}
	role, err := s.repo.GetCustomRole(ctx, database.GetCustomRoleParams{ID: rid, WorkspaceID: c.ws})
	if err != nil {
		return nil, notFound(err)
	}
	arg := database.UpdateCustomRoleParams{
		ID: rid, WorkspaceID: c.ws, Name: role.Name, Description: role.Description, Color: role.Color,
		Permissions: role.Permissions, Position: role.Position,
	}
	if req.Name != nil {
		if arg.Name, err = cleanRoleName(*req.Name); err != nil {
			return nil, err
		}
	}
	if req.Description != nil {
		arg.Description = strings.TrimSpace(*req.Description)
	}
	if req.Color != nil {
		if !validHue(*req.Color, false) {
			return nil, invalid("Màu không hợp lệ")
		}
		arg.Color = *req.Color
	}
	if req.Permissions != nil {
		if arg.Permissions, err = normalizePermissions(*req.Permissions); err != nil {
			return nil, err
		}
	}
	if req.Position != nil {
		arg.Position = int32(max(0, *req.Position))
	}
	if arg.Permissions == nil {
		arg.Permissions = []string{}
	}
	if _, err := s.repo.UpdateCustomRole(ctx, arg); err != nil {
		if isUniqueViolation(err) {
			return nil, ConflictError{Msg: "Đã có vai trò cùng tên"}
		}
		return nil, notFound(err)
	}
	resp, err := s.roleResponse(ctx, c.ws, roleID)
	if err != nil {
		return nil, err
	}
	s.broadcast(ctx, c.ws, "org.role.updated", roleID, callerID, resp)
	return resp, nil
}

// DeleteRole removes a custom role; its members lose its permissions. Holder only.
func (s *Service) DeleteRole(ctx context.Context, workspaceID, callerID, roleID string) error {
	c, err := s.caller(ctx, workspaceID, callerID)
	if err != nil {
		return err
	}
	if !c.grant.IsHolder() {
		return ErrForbidden
	}
	rid, err := parseID(roleID, "roleId")
	if err != nil {
		return err
	}
	n, err := s.repo.DeleteCustomRole(ctx, database.DeleteCustomRoleParams{ID: rid, WorkspaceID: c.ws})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	s.broadcast(ctx, c.ws, "org.role.deleted", roleID, callerID, nil)
	return nil
}

// SetMemberRoles replaces the custom roles of a member. The caller needs members.manage and,
// unless they are the holder, every permission of each role they add or take away: nobody can
// hand out (or strip) more than they have themselves. Only the holder changes the holder's roles.
func (s *Service) SetMemberRoles(ctx context.Context, workspaceID, callerID, userID string, req SetMemberRolesRequest) (*MemberRolesResponse, error) {
	c, err := s.require(ctx, workspaceID, callerID, access.MembersManage)
	if err != nil {
		return nil, err
	}
	target, err := parseID(userID, "userId")
	if err != nil {
		return nil, err
	}
	tg, err := s.repo.Access(ctx, c.ws, target)
	if err != nil {
		return nil, err
	}
	if !tg.IsMember() {
		return nil, ErrNotFound
	}
	if tg.IsHolder() && !c.grant.IsHolder() {
		return nil, ErrForbidden
	}
	roles, err := s.repo.ListCustomRoles(ctx, c.ws)
	if err != nil {
		return nil, err
	}
	byID := map[string]database.CustomRole{}
	for _, r := range roles {
		byID[pgutil.UUIDToString(r.ID)] = r
	}
	want := []string{}
	for _, id := range req.RoleIDs {
		if _, ok := byID[id]; !ok {
			return nil, invalid("Vai trò %q không tồn tại", id)
		}
		if !slices.Contains(want, id) {
			want = append(want, id)
		}
	}
	currentIDs, err := s.repo.ListMemberRoleIDs(ctx, database.ListMemberRoleIDsParams{WorkspaceID: c.ws, UserID: target})
	if err != nil {
		return nil, err
	}
	have := []string{}
	for _, id := range currentIDs {
		have = append(have, pgutil.UUIDToString(id))
	}
	var add, remove []string
	for _, id := range want {
		if !slices.Contains(have, id) {
			add = append(add, id)
		}
	}
	for _, id := range have {
		if !slices.Contains(want, id) {
			remove = append(remove, id)
		}
	}
	if !c.grant.IsHolder() {
		for _, id := range append(slices.Clone(add), remove...) {
			r, ok := byID[id]
			if !ok {
				continue
			}
			for _, p := range r.Permissions {
				if !c.grant.Can(access.Permission(p)) {
					return nil, ForbiddenRole(r.Name)
				}
			}
		}
	}
	err = s.repo.ExecTx(ctx, func(tx Repository) error {
		for _, id := range add {
			if err := tx.AddMemberRole(ctx, database.AddMemberRoleParams{RoleID: pgutil.MustUUID(id), WorkspaceID: c.ws, UserID: target}); err != nil {
				return err
			}
		}
		for _, id := range remove {
			if err := tx.RemoveMemberRole(ctx, database.RemoveMemberRoleParams{RoleID: pgutil.MustUUID(id), WorkspaceID: c.ws, UserID: target}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	resp := &MemberRolesResponse{UserID: userID, RoleIDs: want}
	if len(add)+len(remove) > 0 {
		s.broadcast(ctx, c.ws, "org.role.assigned", userID, callerID, resp)
	}
	return resp, nil
}

// ForbiddenRole is returned when the caller lacks a permission of a role they try to assign.
type ForbiddenRole string

func (e ForbiddenRole) Error() string {
	return fmt.Sprintf("Bạn không thể gán hoặc gỡ vai trò %q vì nó có quyền mà bạn không có", string(e))
}

func (e ForbiddenRole) Is(target error) bool { return target == ErrForbidden }
