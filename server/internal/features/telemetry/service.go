package telemetry

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"regexp"
	"slices"
	"strings"

	"github.com/alexcao194/kairso/internal/config"
	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/pkg/pgutil"
)

var (
	// ErrNotCollector: this server doesn't receive pings (only the project's own server does).
	ErrNotCollector = errors.New("telemetry collector is not enabled on this server")
	// ErrTooMany: too many new instances registered from one network in 24 hours.
	ErrTooMany = errors.New("too many registrations from this network")
	// ErrUnknown: the instance ID and token don't match a registered instance.
	ErrUnknown = errors.New("unknown instance")
	// ErrInvalid: the request is malformed.
	ErrInvalid = errors.New("invalid telemetry request")
)

// maxRegistrationsPerNetwork caps how many instances one /24 (or /48) can register a day, so a
// script can't inflate the count by registering thousands of IDs.
const maxRegistrationsPerNetwork = 5

var (
	versionRe  = regexp.MustCompile(`^[A-Za-z0-9._+-]{0,40}$`)
	platformRe = regexp.MustCompile(`^[a-z0-9_]{1,16}/[a-z0-9_]{1,16}$`)
	buckets    = []string{"0", "1-5", "6-20", "21-100", "101-500", "500+"}
)

// Service is the collector side: registrations, pings and the instance count.
type Service interface {
	Enabled() bool
	Register(ctx context.Context, ip string, req RegisterRequest) (*RegisterResponse, error)
	Ping(ctx context.Context, ip string, req PingRequest) error
	Fleet(ctx context.Context) (*FleetResponse, error)
}

type service struct {
	repo Repository
	cfg  *config.AppConfig
	key  []byte
}

func NewService(repo Repository, cfg *config.AppConfig) Service {
	// The signing key is derived from JWT_SECRET, so tokens can't be forged without the server's secret.
	mac := hmac.New(sha256.New, []byte(cfg.JWTSecret))
	mac.Write([]byte("kairso-telemetry-v1"))
	return &service{repo: repo, cfg: cfg, key: mac.Sum(nil)}
}

func (s *service) Enabled() bool { return s.cfg.TelemetryCollector }

func (s *service) sign(parts ...string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(mac.Sum(nil))
}

// networkHash is a keyed hash of the sender's /24 (IPv4) or /48 (IPv6): enough to group pings by
// network without storing anyone's address.
func (s *service) networkHash(ip string) string {
	addr := net.ParseIP(strings.TrimSpace(ip))
	network := ip
	if v4 := addr.To4(); v4 != nil {
		network = v4.Mask(net.CIDRMask(24, 32)).String()
	} else if addr != nil {
		network = addr.Mask(net.CIDRMask(48, 128)).String()
	}
	return s.sign("network", network)[:32]
}

func (s *service) Register(ctx context.Context, ip string, req RegisterRequest) (*RegisterResponse, error) {
	if !s.Enabled() {
		return nil, ErrNotCollector
	}
	if !versionRe.MatchString(req.Version) {
		return nil, ErrInvalid
	}
	netHash := s.networkHash(ip)
	n, err := s.repo.RecentRegistrations(ctx, netHash)
	if err != nil {
		return nil, err
	}
	if n >= maxRegistrationsPerNetwork {
		return nil, ErrTooMany
	}
	id, err := s.repo.CreateInstance(ctx, netHash, req.Version)
	if err != nil {
		return nil, err
	}
	instanceID := pgutil.UUIDToString(id)
	return &RegisterResponse{InstanceID: instanceID, Token: s.sign("instance", instanceID)}, nil
}

func (s *service) Ping(ctx context.Context, ip string, req PingRequest) error {
	if !s.Enabled() {
		return ErrNotCollector
	}
	id, err := pgutil.ParseUUID(req.InstanceID)
	if err != nil || !hmac.Equal([]byte(req.Token), []byte(s.sign("instance", req.InstanceID))) {
		return ErrUnknown
	}
	if !versionRe.MatchString(req.Version) || (req.Platform != "" && !platformRe.MatchString(req.Platform)) {
		return ErrInvalid
	}
	if !slices.Contains(buckets, req.UsersBucket) {
		req.UsersBucket = ""
	}
	if !slices.Contains(buckets, req.WorkspacesBucket) {
		req.WorkspacesBucket = ""
	}
	found, err := s.repo.TouchInstance(ctx, database.TouchTelemetryInstanceParams{
		ID: id, Version: req.Version, Platform: req.Platform, UsersBucket: req.UsersBucket, WorkspacesBucket: req.WorkspacesBucket,
	})
	if err != nil {
		return err
	}
	if !found {
		return ErrUnknown
	}
	return s.repo.RecordPing(ctx, database.UpsertTelemetryPingParams{InstanceID: id, IpHash: s.networkHash(ip), Version: req.Version})
}

func (s *service) Fleet(ctx context.Context) (*FleetResponse, error) {
	if !s.Enabled() {
		return nil, ErrNotCollector
	}
	sum, err := s.repo.Summary(ctx)
	if err != nil {
		return nil, err
	}
	daily, err := s.repo.Daily(ctx, 30)
	if err != nil {
		return nil, err
	}
	versions, err := s.repo.Versions(ctx)
	if err != nil {
		return nil, err
	}
	sizes, err := s.repo.Sizes(ctx)
	if err != nil {
		return nil, err
	}
	resp := fleetResponse(sum, daily, versions, sizes)
	return &resp, nil
}
