package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/alexcao194/kairso/internal/config"
	"github.com/alexcao194/kairso/pkg/buildinfo"
	"github.com/alexcao194/kairso/pkg/pgutil"
)

// Sender reports this server to the collector once a day: an instance ID, the version, the
// platform and coarse user/workspace ranges. Nothing else. KAIRSO_TELEMETRY=false turns it off.
type Sender struct {
	repo    Repository
	cfg     *config.AppConfig
	client  *http.Client
	version string
}

func NewSender(repo Repository, cfg *config.AppConfig) *Sender {
	return &Sender{repo: repo, cfg: cfg, client: &http.Client{Timeout: 10 * time.Second}, version: buildinfo.Version}
}

// Start runs the daily ping in the background until ctx ends.
func (s *Sender) Start(ctx context.Context) {
	if !s.cfg.Telemetry {
		slog.Info("Anonymous usage ping is off (KAIRSO_TELEMETRY=false)")
		return
	}
	if s.version == "dev" {
		return // development builds are not counted
	}
	slog.Info("Anonymous usage ping is on: once a day this server sends its version and rough user/workspace counts to " + s.cfg.TelemetryURL + ". Set KAIRSO_TELEMETRY=false to turn it off.")
	go func() {
		// First ping a few minutes after start, then every ~24h. The jitter spreads servers out.
		wait := 2*time.Minute + time.Duration(rand.IntN(600))*time.Second
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			if err := s.Send(ctx); err != nil {
				slog.Debug("usage ping failed", "error", err)
			}
			wait = 23*time.Hour + time.Duration(rand.IntN(7200))*time.Second
		}
	}()
}

// Send registers this server if it has no ID yet, then sends one ping.
func (s *Sender) Send(ctx context.Context) error {
	ident, err := s.repo.Identity(ctx)
	if err != nil {
		return err
	}
	instanceID, token := pgutil.UUIDToString(ident.TelemetryInstanceID), ident.TelemetryToken
	if !ident.TelemetryInstanceID.Valid || token == "" {
		var reg RegisterResponse
		if _, err := s.post(ctx, "/register", RegisterRequest{Version: s.version}, &reg); err != nil {
			return fmt.Errorf("register: %w", err)
		}
		id, err := pgutil.ParseUUID(reg.InstanceID)
		if err != nil || reg.Token == "" {
			return fmt.Errorf("register: bad answer")
		}
		if err := s.repo.SetIdentity(ctx, id, reg.Token); err != nil {
			return err
		}
		instanceID, token = reg.InstanceID, reg.Token
	}
	counts, err := s.repo.LocalCounts(ctx)
	if err != nil {
		return err
	}
	status, err := s.post(ctx, "/ping", PingRequest{
		InstanceID: instanceID, Token: token, Version: s.version, Platform: runtime.GOOS + "/" + runtime.GOARCH,
		UsersBucket: bucket(int(counts.Users)), WorkspacesBucket: bucket(int(counts.Workspaces)),
	}, nil)
	if status == http.StatusUnauthorized {
		// The collector doesn't know this ID (e.g. its data was reset): register again next time.
		_ = s.repo.SetIdentity(ctx, ident.TelemetryInstanceID, "")
	}
	if err != nil {
		return fmt.Errorf("ping: %w", err)
	}
	return s.repo.MarkSent(ctx)
}

func (s *Sender) post(ctx context.Context, path string, body, out any) (int, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(s.cfg.TelemetryURL, "/")+path, bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "kairso-server/"+s.version)
	res, err := s.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return res.StatusCode, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	if out != nil {
		return res.StatusCode, json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode, nil
}
