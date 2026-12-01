package telemetry

import (
	"github.com/alexcao194/kairso/internal/database"
	"github.com/alexcao194/kairso/pkg/pgutil"
)

// RegisterRequest is a server asking the collector for an instance ID.
type RegisterRequest struct {
	Version string `json:"version"`
}

// RegisterResponse is the identity the server sends with every ping.
type RegisterResponse struct {
	InstanceID string `json:"instanceId"`
	Token      string `json:"token"`
}

// PingRequest is the daily "still running" report. Only sizes in ranges: no names, emails or content.
type PingRequest struct {
	InstanceID       string `json:"instanceId"`
	Token            string `json:"token"`
	Version          string `json:"version"`
	Platform         string `json:"platform"`
	UsersBucket      string `json:"usersBucket" enums:"0,1-5,6-20,21-100,101-500,500+"`
	WorkspacesBucket string `json:"workspacesBucket" enums:"0,1-5,6-20,21-100,101-500,500+"`
}

// FleetCount is a number of instances for one label (a version, a size range or a day).
type FleetCount struct {
	Label     string `json:"label"`
	Instances int    `json:"instances"`
}

// FleetResponse is the instance count shown to the project's own admins on the collector.
type FleetResponse struct {
	// Instances that pinged in the last 24 hours, 7 days and 30 days.
	Active1d  int `json:"active1d"`
	Active7d  int `json:"active7d"`
	Active30d int `json:"active30d"`
	// Active in 30 days and pinged on at least two different days (leaves out one-off and fake registrations).
	Verified30d int `json:"verified30d"`
	// Distinct sender networks in 30 days: far fewer networks than instances hints at fake pings.
	Networks30d     int          `json:"networks30d"`
	RegisteredTotal int          `json:"registeredTotal"`
	Daily           []FleetCount `json:"daily"`
	Versions        []FleetCount `json:"versions"`
	Sizes           []FleetCount `json:"sizes"`
}

// bucket turns a count into a coarse range, so a ping never carries an exact size.
func bucket(n int) string {
	switch {
	case n <= 0:
		return "0"
	case n <= 5:
		return "1-5"
	case n <= 20:
		return "6-20"
	case n <= 100:
		return "21-100"
	case n <= 500:
		return "101-500"
	default:
		return "500+"
	}
}

func fleetResponse(sum database.TelemetrySummaryRow, daily []database.TelemetryDailyRow, versions []database.TelemetryVersionsRow, sizes []database.TelemetrySizesRow) FleetResponse {
	resp := FleetResponse{
		Active1d: int(sum.Active1d), Active7d: int(sum.Active7d), Active30d: int(sum.Active30d),
		Verified30d: int(sum.Verified30d), Networks30d: int(sum.Networks30d), RegisteredTotal: int(sum.RegisteredTotal),
		Daily: []FleetCount{}, Versions: []FleetCount{}, Sizes: []FleetCount{},
	}
	for _, d := range daily {
		resp.Daily = append(resp.Daily, FleetCount{Label: pgutil.DateString(d.Day), Instances: int(d.Instances)})
	}
	for _, v := range versions {
		label := v.Version
		if label == "" {
			label = "?"
		}
		resp.Versions = append(resp.Versions, FleetCount{Label: label, Instances: int(v.Instances)})
	}
	for _, s := range sizes {
		label := s.Bucket
		if label == "" {
			label = "?"
		}
		resp.Sizes = append(resp.Sizes, FleetCount{Label: label, Instances: int(s.Instances)})
	}
	return resp
}
