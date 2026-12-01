package telemetry

import (
	"context"

	"github.com/alexcao194/kairso/internal/database"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository is the data access for both sides: this server's identity (sender) and the
// received pings (collector).
type Repository interface {
	Identity(ctx context.Context) (database.GetTelemetryIdentityRow, error)
	SetIdentity(ctx context.Context, id pgtype.UUID, token string) error
	MarkSent(ctx context.Context) error
	LocalCounts(ctx context.Context) (database.TelemetryLocalCountsRow, error)

	RecentRegistrations(ctx context.Context, ipHash string) (int, error)
	CreateInstance(ctx context.Context, ipHash, version string) (pgtype.UUID, error)
	TouchInstance(ctx context.Context, arg database.TouchTelemetryInstanceParams) (bool, error)
	RecordPing(ctx context.Context, arg database.UpsertTelemetryPingParams) error

	Summary(ctx context.Context) (database.TelemetrySummaryRow, error)
	Daily(ctx context.Context, days int) ([]database.TelemetryDailyRow, error)
	Versions(ctx context.Context) ([]database.TelemetryVersionsRow, error)
	Sizes(ctx context.Context) ([]database.TelemetrySizesRow, error)
}

type repository struct {
	q *database.Queries
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{q: database.New(pool)}
}

func (r *repository) Identity(ctx context.Context) (database.GetTelemetryIdentityRow, error) {
	return r.q.GetTelemetryIdentity(ctx)
}

func (r *repository) SetIdentity(ctx context.Context, id pgtype.UUID, token string) error {
	return r.q.SetTelemetryIdentity(ctx, database.SetTelemetryIdentityParams{TelemetryInstanceID: id, TelemetryToken: token})
}

func (r *repository) MarkSent(ctx context.Context) error { return r.q.MarkTelemetrySent(ctx) }

func (r *repository) LocalCounts(ctx context.Context) (database.TelemetryLocalCountsRow, error) {
	return r.q.TelemetryLocalCounts(ctx)
}

func (r *repository) RecentRegistrations(ctx context.Context, ipHash string) (int, error) {
	n, err := r.q.CountTelemetryRegistrations(ctx, ipHash)
	return int(n), err
}

func (r *repository) CreateInstance(ctx context.Context, ipHash, version string) (pgtype.UUID, error) {
	return r.q.CreateTelemetryInstance(ctx, database.CreateTelemetryInstanceParams{IpHash: ipHash, Version: version})
}

func (r *repository) TouchInstance(ctx context.Context, arg database.TouchTelemetryInstanceParams) (bool, error) {
	n, err := r.q.TouchTelemetryInstance(ctx, arg)
	return n > 0, err
}

func (r *repository) RecordPing(ctx context.Context, arg database.UpsertTelemetryPingParams) error {
	return r.q.UpsertTelemetryPing(ctx, arg)
}

func (r *repository) Summary(ctx context.Context) (database.TelemetrySummaryRow, error) {
	return r.q.TelemetrySummary(ctx)
}

func (r *repository) Daily(ctx context.Context, days int) ([]database.TelemetryDailyRow, error) {
	return r.q.TelemetryDaily(ctx, int32(days))
}

func (r *repository) Versions(ctx context.Context) ([]database.TelemetryVersionsRow, error) {
	return r.q.TelemetryVersions(ctx)
}

func (r *repository) Sizes(ctx context.Context) ([]database.TelemetrySizesRow, error) {
	return r.q.TelemetrySizes(ctx)
}
