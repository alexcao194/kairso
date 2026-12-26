package workspace

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// KAIRSO_TEST_DATABASE_URL=postgres://… go test ./internal/features/workspace/
func TestMemberProfile(t *testing.T) {
	url := os.Getenv("KAIRSO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("KAIRSO_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	svc := NewService(NewRepository(pool))

	user := func(alias string) (id string) {
		t.Helper()
		alias += time.Now().Format("150405.000000")
		if err := pool.QueryRow(ctx, `INSERT INTO users (name, alias, firebase_uid, phone, birthday) VALUES ('Lan', $1, $1, '0900', '1999-02-03') RETURNING id`, alias).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	lan, outsider := user("lan"), user("out")
	ws, err := svc.CreateWorkspace(ctx, lan, CreateWorkspaceRequest{Name: "Profile"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.GetMemberProfile(ctx, ws.ID, lan)
	if err != nil || p.Name != "Lan" || p.Phone != "0900" || p.Birthday != "1999-02-03" || p.Role != WorkspaceRoleHolder {
		t.Fatalf("profile %+v %v", p, err)
	}
	for _, id := range []string{outsider, "not-an-id"} {
		if _, err := svc.GetMemberProfile(ctx, ws.ID, id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("profile of %s: %v", id, err)
		}
	}
}
