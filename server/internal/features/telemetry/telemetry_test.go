package telemetry

import (
	"context"
	"errors"
	"testing"

	"github.com/alexcao194/kairso/internal/config"
	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/pkg/pgutil"
	"github.com/jackc/pgx/v5/pgtype"
)

// fakeRepo keeps instances in memory.
type fakeRepo struct {
	Repository
	regs    map[string]int
	known   map[string]bool
	pings   []database.UpsertTelemetryPingParams
	touched []database.TouchTelemetryInstanceParams
}

func newFake() *fakeRepo { return &fakeRepo{regs: map[string]int{}, known: map[string]bool{}} }

func (f *fakeRepo) RecentRegistrations(_ context.Context, ip string) (int, error) { return f.regs[ip], nil }

func (f *fakeRepo) CreateInstance(_ context.Context, ip, _ string) (pgtype.UUID, error) {
	f.regs[ip]++
	id := pgutil.MustUUID("00000000-0000-4000-8000-00000000000" + string(rune('0'+len(f.known))))
	f.known[pgutil.UUIDToString(id)] = true
	return id, nil
}

func (f *fakeRepo) TouchInstance(_ context.Context, arg database.TouchTelemetryInstanceParams) (bool, error) {
	f.touched = append(f.touched, arg)
	return f.known[pgutil.UUIDToString(arg.ID)], nil
}

func (f *fakeRepo) RecordPing(_ context.Context, arg database.UpsertTelemetryPingParams) error {
	f.pings = append(f.pings, arg)
	return nil
}

func newSvc(repo Repository, collector bool) *service {
	return NewService(repo, &config.AppConfig{JWTSecret: "test-secret", TelemetryCollector: collector}).(*service)
}

func TestBucket(t *testing.T) {
	cases := map[int]string{0: "0", 1: "1-5", 5: "1-5", 6: "6-20", 100: "21-100", 101: "101-500", 501: "500+"}
	for n, want := range cases {
		if got := bucket(n); got != want {
			t.Errorf("bucket(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestNotCollector(t *testing.T) {
	s := newSvc(newFake(), false)
	if _, err := s.Register(context.Background(), "1.2.3.4", RegisterRequest{Version: "v2.1.0"}); !errors.Is(err, ErrNotCollector) {
		t.Fatalf("register on a non-collector: %v", err)
	}
	if _, err := s.Fleet(context.Background()); !errors.Is(err, ErrNotCollector) {
		t.Fatalf("fleet on a non-collector: %v", err)
	}
}

func TestRegisterAndPing(t *testing.T) {
	repo := newFake()
	s := newSvc(repo, true)
	reg, err := s.Register(context.Background(), "203.0.113.7", RegisterRequest{Version: "v2.1.0"})
	if err != nil {
		t.Fatal(err)
	}
	ping := PingRequest{InstanceID: reg.InstanceID, Token: reg.Token, Version: "v2.1.0", Platform: "linux/amd64", UsersBucket: "6-20", WorkspacesBucket: "bogus"}
	if err := s.Ping(context.Background(), "203.0.113.9", ping); err != nil {
		t.Fatalf("valid ping: %v", err)
	}
	if len(repo.pings) != 1 || repo.touched[0].WorkspacesBucket != "" || repo.touched[0].UsersBucket != "6-20" {
		t.Fatalf("ping not stored as expected: %+v %+v", repo.pings, repo.touched)
	}
	// Same /24: same network hash, and no raw address stored.
	if repo.pings[0].IpHash != s.networkHash("203.0.113.200") || repo.pings[0].IpHash == "203.0.113.9" {
		t.Fatalf("network hash = %q", repo.pings[0].IpHash)
	}
}

func TestPingRejectsForgedToken(t *testing.T) {
	repo := newFake()
	s := newSvc(repo, true)
	reg, _ := s.Register(context.Background(), "198.51.100.1", RegisterRequest{Version: "v2.1.0"})
	forged := PingRequest{InstanceID: reg.InstanceID, Token: "deadbeef", Version: "v2.1.0"}
	if err := s.Ping(context.Background(), "198.51.100.1", forged); !errors.Is(err, ErrUnknown) {
		t.Fatalf("forged token: %v", err)
	}
	// A token for a made-up ID signed with another server's secret doesn't work either.
	other := newSvc(newFake(), true)
	fake := "11111111-1111-4111-8111-111111111111"
	if err := s.Ping(context.Background(), "198.51.100.1", PingRequest{InstanceID: fake, Token: other.sign("instance", fake)}); !errors.Is(err, ErrUnknown) {
		t.Fatalf("token from another key: %v", err)
	}
	if len(repo.pings) != 0 {
		t.Fatalf("rejected pings were stored: %+v", repo.pings)
	}
}

func TestRegisterRateLimitPerNetwork(t *testing.T) {
	s := newSvc(newFake(), true)
	for i := range maxRegistrationsPerNetwork {
		if _, err := s.Register(context.Background(), "192.0.2.10", RegisterRequest{Version: "v2.1.0"}); err != nil {
			t.Fatalf("registration %d: %v", i+1, err)
		}
	}
	// Another address in the same /24 is the same network.
	if _, err := s.Register(context.Background(), "192.0.2.99", RegisterRequest{Version: "v2.1.0"}); !errors.Is(err, ErrTooMany) {
		t.Fatalf("over the limit: %v", err)
	}
	if _, err := s.Register(context.Background(), "192.0.3.1", RegisterRequest{Version: "v2.1.0"}); err != nil {
		t.Fatalf("other network: %v", err)
	}
}

func TestRejectsJunk(t *testing.T) {
	repo := newFake()
	s := newSvc(repo, true)
	if _, err := s.Register(context.Background(), "1.1.1.1", RegisterRequest{Version: "<script>"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad version: %v", err)
	}
	reg, _ := s.Register(context.Background(), "1.1.1.1", RegisterRequest{Version: "v2.1.0"})
	bad := PingRequest{InstanceID: reg.InstanceID, Token: reg.Token, Version: "v2.1.0", Platform: "linux/amd64; rm -rf"}
	if err := s.Ping(context.Background(), "1.1.1.1", bad); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad platform: %v", err)
	}
}
