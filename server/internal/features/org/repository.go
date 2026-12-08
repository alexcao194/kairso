package org

import (
	"context"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/internal/features/access"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository is the data access of custom roles, the org chart and the office map. Most methods
// are the sqlc queries themselves (promoted from the embedded *database.Queries).
type Repository interface {
	ExecTx(ctx context.Context, fn func(Repository) error) error
	Access(ctx context.Context, workspaceID, userID pgtype.UUID) (access.Grant, error)

	ListCustomRoles(ctx context.Context, workspaceID pgtype.UUID) ([]database.CustomRole, error)
	GetCustomRole(ctx context.Context, arg database.GetCustomRoleParams) (database.CustomRole, error)
	CountCustomRoles(ctx context.Context, workspaceID pgtype.UUID) (int64, error)
	CreateCustomRole(ctx context.Context, arg database.CreateCustomRoleParams) (database.CustomRole, error)
	UpdateCustomRole(ctx context.Context, arg database.UpdateCustomRoleParams) (database.CustomRole, error)
	DeleteCustomRole(ctx context.Context, arg database.DeleteCustomRoleParams) (int64, error)
	ListCustomRoleAssignments(ctx context.Context, workspaceID pgtype.UUID) ([]database.ListCustomRoleAssignmentsRow, error)
	ListMemberRoleIDs(ctx context.Context, arg database.ListMemberRoleIDsParams) ([]pgtype.UUID, error)
	AddMemberRole(ctx context.Context, arg database.AddMemberRoleParams) error
	RemoveMemberRole(ctx context.Context, arg database.RemoveMemberRoleParams) error
	IsWorkspaceMember(ctx context.Context, arg database.IsWorkspaceMemberParams) (bool, error)

	ListOrgNodes(ctx context.Context, workspaceID pgtype.UUID) ([]database.OrgNode, error)
	GetOrgNode(ctx context.Context, arg database.GetOrgNodeParams) (database.OrgNode, error)
	CreateOrgNode(ctx context.Context, arg database.CreateOrgNodeParams) (database.OrgNode, error)
	UpdateOrgNode(ctx context.Context, arg database.UpdateOrgNodeParams) (database.OrgNode, error)
	ShiftOrgSiblings(ctx context.Context, arg database.ShiftOrgSiblingsParams) error
	ReparentOrgChildren(ctx context.Context, arg database.ReparentOrgChildrenParams) error
	DeleteOrgNode(ctx context.Context, arg database.DeleteOrgNodeParams) (int64, error)
	NextOrgPosition(ctx context.Context, arg database.NextOrgPositionParams) (int32, error)

	ListOfficeBuildings(ctx context.Context, workspaceID pgtype.UUID) ([]database.OfficeBuilding, error)
	GetOfficeBuilding(ctx context.Context, arg database.GetOfficeBuildingParams) (database.OfficeBuilding, error)
	CreateOfficeBuilding(ctx context.Context, arg database.CreateOfficeBuildingParams) (database.OfficeBuilding, error)
	UpdateOfficeBuilding(ctx context.Context, arg database.UpdateOfficeBuildingParams) (database.OfficeBuilding, error)
	DeleteOfficeBuilding(ctx context.Context, arg database.DeleteOfficeBuildingParams) (int64, error)
	ListOfficeFloors(ctx context.Context, workspaceID pgtype.UUID) ([]database.ListOfficeFloorsRow, error)
	GetOfficeFloor(ctx context.Context, arg database.GetOfficeFloorParams) (database.OfficeFloor, error)
	CreateOfficeFloor(ctx context.Context, arg database.CreateOfficeFloorParams) (database.OfficeFloor, error)
	UpdateOfficeFloor(ctx context.Context, arg database.UpdateOfficeFloorParams) (database.OfficeFloor, error)
	DeleteOfficeFloor(ctx context.Context, arg database.DeleteOfficeFloorParams) (int64, error)
	ListOfficeSeats(ctx context.Context, workspaceID pgtype.UUID) ([]database.OfficeSeat, error)
	ListFloorSeats(ctx context.Context, floorID pgtype.UUID) ([]database.OfficeSeat, error)
	UpsertOfficeSeat(ctx context.Context, arg database.UpsertOfficeSeatParams) (database.OfficeSeat, error)
	GetSeatOnItem(ctx context.Context, arg database.GetSeatOnItemParams) (pgtype.UUID, error)
	DeleteOfficeSeat(ctx context.Context, arg database.DeleteOfficeSeatParams) (int64, error)
	DetachOfficeSeatsFromItems(ctx context.Context, arg database.DetachOfficeSeatsFromItemsParams) error
	MoveOfficeSeatsToItem(ctx context.Context, arg database.MoveOfficeSeatsToItemParams) error
}

type repository struct {
	*database.Queries
	db *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{Queries: database.New(pool), db: pool}
}

func (r *repository) ExecTx(ctx context.Context, fn func(Repository) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	if err := fn(&repository{Queries: r.Queries.WithTx(tx), db: r.db}); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

func (r *repository) Access(ctx context.Context, workspaceID, userID pgtype.UUID) (access.Grant, error) {
	return access.LoadUUID(ctx, r.Queries, workspaceID, userID)
}
