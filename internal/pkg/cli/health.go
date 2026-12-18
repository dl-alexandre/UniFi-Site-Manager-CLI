package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/dl-alexandre/UniFi-Site-Manager-CLI/internal/pkg/api"
)

type HealthCmd struct {
	Report HealthReportCmd `cmd:"" help:"Create a site network health report"`
}

type HealthReportCmd struct {
	SiteID string `arg:"" help:"Site ID to report on"`
}

type networkHealthReport struct {
	GeneratedAt time.Time                `json:"generated_at"`
	Site        networkHealthSite        `json:"site"`
	Status      string                   `json:"status"`
	Summary     networkHealthSummary     `json:"summary"`
	Subsystems  []networkHealthSubsystem `json:"subsystems"`
	Devices     []networkHealthDevice    `json:"devices"`
}

type networkHealthSite struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type networkHealthSummary struct {
	TotalDevices     int `json:"total_devices"`
	OnlineDevices    int `json:"online_devices"`
	OfflineDevices   int `json:"offline_devices"`
	PendingDevices   int `json:"pending_devices"`
	UnknownDevices   int `json:"unknown_devices"`
	ConnectedClients int `json:"connected_clients"`
}

type networkHealthSubsystem struct {
	Name         string `json:"name"`
	Disconnected int    `json:"disconnected"`
	Status       string `json:"status"`
	Adopted      int    `json:"adopted"`
	Disabled     int    `json:"disabled"`
	Pending      int    `json:"pending"`
	GatewayCount int    `json:"gateways,omitempty"`
}

// This projection leaves out MAC addresses, IP addresses, and raw API statistics.
type networkHealthDevice struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Type    string `json:"type,omitempty"`
	Model   string `json:"model,omitempty"`
	Version string `json:"version,omitempty"`
	Status  string `json:"status"`
}

func (c *HealthReportCmd) Run(ctx *CLIContext) error {
	if c.SiteID == "" {
		return &api.ValidationError{Message: "site ID is required"}
	}
	siteName := c.SiteID
	if siteResp, err := ctx.Client.GetSite(c.SiteID); err == nil && siteResp != nil && siteResp.Data.Name != "" {
		siteName = siteResp.Data.Name
	}
	health, err := ctx.Client.GetSiteHealth(c.SiteID)
	if err != nil {
		return fmt.Errorf("get site health: %w", err)
	}
	devices, err := listAllHealthDevices(ctx.Client, c.SiteID)
	if err != nil {
		return fmt.Errorf("list devices: %w", err)
	}
	report := buildNetworkHealthReport(c.SiteID, siteName, health.Data, devices)
	if ctx.Format == "json" {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(data))
		return nil
	}
	printNetworkHealthReport(report)
	return nil
}

func listAllHealthDevices(client api.SiteManager, siteID string) ([]api.Device, error) {
	devices := make([]api.Device, 0)
	nextToken := ""
	seen := map[string]bool{}
	for {
		resp, err := client.ListDevices(siteID, 0, nextToken)
		if err != nil {
			return nil, err
		}
		devices = append(devices, resp.Data...)
		nextToken = resp.NextToken
		if nextToken == "" {
			return devices, nil
		}
		if seen[nextToken] {
			return nil, fmt.Errorf("device pagination repeated token %q", nextToken)
		}
		seen[nextToken] = true
	}
}

func buildNetworkHealthReport(siteID, siteName string, health []api.HealthStatus, devices []api.Device) networkHealthReport {
	report := networkHealthReport{
		GeneratedAt: time.Now().UTC(),
		Site:        networkHealthSite{ID: siteID, Name: siteName},
		Status:      "healthy",
		Summary:     networkHealthSummary{TotalDevices: len(devices)},
		Subsystems:  make([]networkHealthSubsystem, 0, len(health)),
		Devices:     make([]networkHealthDevice, 0, len(devices)),
	}
	for _, subsystem := range health {
		report.Subsystems = append(report.Subsystems, networkHealthSubsystem{
			Name: subsystem.Subsystem, Status: subsystem.Status,
			Adopted: subsystem.NumAdopted, Disabled: subsystem.NumDisabled,
			Pending: subsystem.NumPending, GatewayCount: subsystem.NumGateway, Disconnected: subsystem.NumDisconnected,
		})
		if subsystem.NumClient > report.Summary.ConnectedClients {
			report.Summary.ConnectedClients = subsystem.NumClient
		}
		if !healthyUSMSubsystemStatus(subsystem.Status) || subsystem.NumDisabled > 0 || subsystem.NumDisconnected > 0 {
			report.Status = "degraded"
		}
	}
	for _, device := range devices {
		status := strings.ToLower(strings.TrimSpace(device.Status))
		switch status {
		case "online", "connected", "adopted", "ok", "healthy":
			report.Summary.OnlineDevices++
		case "pending", "adopting":
			report.Summary.PendingDevices++
		case "offline", "disconnected", "unreachable":
			report.Summary.OfflineDevices++
			report.Status = "degraded"
		default:
			report.Summary.UnknownDevices++
		}
		report.Devices = append(report.Devices, networkHealthDevice{
			ID: device.ID, Name: device.Name, Type: device.Type, Model: device.Model,
			Version: device.Version, Status: device.Status,
		})
	}
	if len(health) == 0 && report.Summary.TotalDevices == report.Summary.UnknownDevices {
		report.Status = "unknown"
	}
	return report
}

func healthyUSMSubsystemStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "ok", "healthy", "online", "connected":
		return true
	default:
		return false
	}
}

func printNetworkHealthReport(report networkHealthReport) {
	fmt.Printf("Site health: %s (%s) — %s\n", report.Site.Name, report.Site.ID, report.Status)
	fmt.Printf("Devices: %d total, %d online, %d offline, %d pending, %d unknown\n",
		report.Summary.TotalDevices, report.Summary.OnlineDevices, report.Summary.OfflineDevices,
		report.Summary.PendingDevices, report.Summary.UnknownDevices)
	fmt.Printf("Connected clients: %d\n", report.Summary.ConnectedClients)
	if len(report.Subsystems) > 0 {
		fmt.Println("Subsystems:")
		for _, subsystem := range report.Subsystems {
			fmt.Printf("  %-12s %-12s adopted=%d disabled=%d disconnected=%d pending=%d\n",
				subsystem.Name, subsystem.Status, subsystem.Adopted, subsystem.Disabled, subsystem.Disconnected, subsystem.Pending)
		}
	}
	if report.Summary.OfflineDevices > 0 {
		fmt.Println("Offline devices:")
		for _, device := range report.Devices {
			if strings.EqualFold(device.Status, "offline") || strings.EqualFold(device.Status, "disconnected") || strings.EqualFold(device.Status, "unreachable") {
				fmt.Printf("  %s %s %s (%s)\n", device.Name, device.Type, device.Model, device.ID)
			}
		}
	}
}
