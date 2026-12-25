// Package access decides what a workspace member may do. Each workspace keeps a permission
// matrix for its built-in roles: the holder always has every permission, while the workspace's
// holder chooses which permissions admins and members get. A role the matrix does not mention
// keeps the default permissions (the behaviour from before the matrix existed).
//
// On top of the built-in role, a member may hold any number of custom roles (table
// custom_roles); each adds its permissions to what the built-in role grants.
package access

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Permission is one thing a workspace member may be allowed to do.
type Permission string

const (
	// WorkspaceSettings: rename the workspace, change its logo and brand colour.
	WorkspaceSettings Permission = "workspace.settings"
	// MembersManage: invite, remove and change the role of workspace members (never above their
	// own role), and manage project members.
	MembersManage Permission = "members.manage"
	// AttendanceManage: attendance settings and sessions, delete records, decide correction
	// requests, edit and approve members' work schedules, the workspace work week.
	AttendanceManage Permission = "attendance.manage"
	// AttendanceViewAll: see every member's attendance, calendar, statistics and daily reports.
	AttendanceViewAll Permission = "attendance.view_all"
	// QuotesManage: create, edit, send and change quotes, customers and quote settings; remove
	// other people's signatures on quotes.
	QuotesManage Permission = "quotes.manage"
	// MeetingsManage: delete other people's minutes, sign minutes as the controller, remove other
	// people's signatures on minutes.
	MeetingsManage Permission = "meetings.manage"
	// FilesManage: manage the workspace's shared files and folders.
	FilesManage Permission = "files.manage"
	// WebhooksManage: manage outgoing webhooks.
	WebhooksManage Permission = "webhooks.manage"
	// PerformanceManage: accept initiatives, rate attitude, see and export members' KPI.
	PerformanceManage Permission = "performance.manage"
	// KPISettings: see and change how KPI is computed.
	KPISettings Permission = "kpi.settings"
	// OrgManage: edit the org chart and the office map (buildings, floors, furniture) and seat
	// anyone. Every member may still move their own seat.
	OrgManage Permission = "org.manage"
	// PayrollManage: see and set everyone's salary, see their bank accounts, export the payroll.
	// Confidential, so admins do not have it unless the holder grants it.
	PayrollManage Permission = "payroll.manage"
)

// Roles of a workspace. They mirror workspace.WorkspaceRole, which imports this package.
const (
	RoleHolder = "holder"
	RoleAdmin  = "admin"
	RoleMember = "member"
)

// All lists every permission in display order.
var All = []Permission{
	WorkspaceSettings, MembersManage, AttendanceManage, AttendanceViewAll, QuotesManage,
	MeetingsManage, FilesManage, WebhooksManage, PerformanceManage, KPISettings, OrgManage, PayrollManage,
}

// EditableRoles are the roles whose permissions the matrix sets.
var EditableRoles = []string{RoleAdmin, RoleMember}

// Defaults are the permissions of a role the matrix does not mention.
func Defaults(role string) []Permission {
	switch role {
	case RoleHolder:
		return slices.Clone(All)
	case RoleAdmin:
		return slices.DeleteFunc(slices.Clone(All), func(p Permission) bool { return p == KPISettings || p == PayrollManage })
	default:
		return []Permission{}
	}
}

// Valid reports whether p is a known permission.
func (p Permission) Valid() bool { return slices.Contains(All, p) }

// Matrix maps an editable role to its permissions.
type Matrix map[string][]Permission

// ParseMatrix reads the stored JSON matrix; unknown roles and permissions are dropped.
func ParseMatrix(raw []byte) Matrix {
	m := Matrix{}
	if len(raw) == 0 {
		return m
	}
	var stored map[string][]Permission
	if err := json.Unmarshal(raw, &stored); err != nil {
		return m
	}
	for _, role := range EditableRoles {
		if perms, ok := stored[role]; ok {
			m[role] = normalize(perms)
		}
	}
	return m
}

// For returns the permissions of role under this matrix.
func (m Matrix) For(role string) []Permission {
	if role == RoleHolder {
		return Defaults(RoleHolder)
	}
	if perms, ok := m[role]; ok {
		return slices.Clone(perms)
	}
	return Defaults(role)
}

// Resolved returns the full matrix, defaults filled in, for every editable role.
func (m Matrix) Resolved() Matrix {
	out := Matrix{}
	for _, role := range EditableRoles {
		out[role] = m.For(role)
	}
	return out
}

// Validate checks a matrix sent by a client: only editable roles and known permissions.
func Validate(m Matrix) error {
	for role, perms := range m {
		if !slices.Contains(EditableRoles, role) {
			return fmt.Errorf("vai trò %q không chỉnh được quyền", role)
		}
		for _, p := range perms {
			if !p.Valid() {
				return fmt.Errorf("quyền %q không tồn tại", p)
			}
		}
	}
	return nil
}

// normalize removes unknown and duplicate permissions and sorts them in display order.
func normalize(perms []Permission) []Permission {
	out := []Permission{}
	for _, p := range All {
		if slices.Contains(perms, p) {
			out = append(out, p)
		}
	}
	return out
}

// Normalize returns m with unknown permissions dropped and every editable role present.
func Normalize(m Matrix) Matrix {
	out := Matrix{}
	for _, role := range EditableRoles {
		if perms, ok := m[role]; ok {
			out[role] = normalize(perms)
		} else {
			out[role] = Defaults(role)
		}
	}
	return out
}

// Grant is what one user may do in one workspace. The zero Grant is a non-member.
type Grant struct {
	Role  string
	perms []Permission
}

// IsMember reports whether the user belongs to the workspace.
func (g Grant) IsMember() bool { return g.Role != "" }

// IsHolder reports whether the user owns the workspace.
func (g Grant) IsHolder() bool { return g.Role == RoleHolder }

// Can reports whether the user has permission p.
func (g Grant) Can(p Permission) bool { return g.IsMember() && slices.Contains(g.perms, p) }

// Permissions lists the user's permissions.
func (g Grant) Permissions() []Permission { return slices.Clone(g.perms) }

// NewGrant builds a grant for role under matrix m (tests, callers that already hold both).
// extra are the permissions of the member's custom roles; unknown keys are ignored.
func NewGrant(role string, m Matrix, extra ...Permission) Grant {
	if role == "" {
		return Grant{}
	}
	perms := m.For(role)
	if len(extra) > 0 {
		perms = normalize(append(perms, extra...))
	}
	return Grant{Role: role, perms: perms}
}

// Strings converts stored permission keys (custom roles keep them as text[]).
func Strings(raw []string) []Permission {
	out := make([]Permission, 0, len(raw))
	for _, s := range raw {
		out = append(out, Permission(s))
	}
	return out
}

// Normalized drops unknown and duplicate permissions and sorts them in display order.
func Normalized(perms []Permission) []Permission { return normalize(perms) }

// Load reads userID's role and the workspace's matrix. A non-member gets the zero Grant and no
// error; malformed IDs are errors.
func Load(ctx context.Context, q *database.Queries, workspaceID, userID string) (Grant, error) {
	wid, err := pgutil.ParseUUID(workspaceID)
	if err != nil {
		return Grant{}, err
	}
	uid, err := pgutil.ParseUUID(userID)
	if err != nil {
		return Grant{}, err
	}
	return LoadUUID(ctx, q, wid, uid)
}

// LoadUUID is Load for callers that already parsed the IDs.
func LoadUUID(ctx context.Context, q *database.Queries, workspaceID, userID pgtype.UUID) (Grant, error) {
	row, err := q.GetWorkspaceAccess(ctx, database.GetWorkspaceAccessParams{WorkspaceID: workspaceID, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Grant{}, nil
	}
	if err != nil {
		return Grant{}, err
	}
	return NewGrant(string(row.Role), ParseMatrix(row.RolePermissions), Strings(row.ExtraPermissions)...), nil
}

// UsersWith lists the members of the workspace who have permission p, except exceptUserID
// (pass "" to keep everyone). Used to pick who gets a notification.
func UsersWith(ctx context.Context, q *database.Queries, workspaceID string, p Permission, exceptUserID string) ([]string, error) {
	wid, err := pgutil.ParseUUID(workspaceID)
	if err != nil {
		return nil, err
	}
	raw, err := q.GetWorkspaceRolePermissions(ctx, wid)
	if errors.Is(err, pgx.ErrNoRows) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := ParseMatrix(raw)
	rows, err := q.ListWorkspaceMemberRoles(ctx, wid)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, row := range rows {
		id := pgutil.UUIDToString(row.UserID)
		if id != exceptUserID && NewGrant(string(row.Role), m, Strings(row.ExtraPermissions)...).Can(p) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}
