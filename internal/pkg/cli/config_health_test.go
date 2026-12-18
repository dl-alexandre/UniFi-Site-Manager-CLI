package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/dl-alexandre/UniFi-Site-Manager-CLI/internal/pkg/api"
	"github.com/dl-alexandre/UniFi-Site-Manager-CLI/internal/pkg/mocks"
	"github.com/dl-alexandre/UniFi-Site-Manager-CLI/internal/pkg/snapshot"
)

func TestMakeSiteManagerSnapshotExcludesWLANPassword(t *testing.T) {
	snapshotData := makeSiteManagerSnapshot("site-1", "Office", nil, []api.WLAN{{
		ID: "wlan-1", Name: "Staff", SSID: "Staff", Password: "never-store-this",
	}})
	data, err := snapshot.Marshal(snapshotData)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "never-store-this") || strings.Contains(string(data), "password") {
		t.Fatalf("snapshot contains WLAN secret data: %s", data)
	}
}

func TestConfigDiffRunsWithoutCloudAuthentication(t *testing.T) {
	t.Setenv("USM_API_KEY", "")
	t.Setenv("USM_LOCAL", "false")
	t.Setenv("USM_HOST", "")
	t.Setenv("USM_USERNAME", "")
	t.Setenv("USM_PASSWORD", "")

	before := snapshot.New("site-manager", "site-1", "Office")
	after := snapshot.New("site-manager", "site-1", "Office")
	after.Configuration.WLANs = []snapshot.WLAN{{ID: "wlan-1", Name: "Guest", SSID: "Guest"}}
	beforePath := t.TempDir() + "/before.json"
	afterPath := t.TempDir() + "/after.json"
	if err := snapshot.Write(beforePath, before); err != nil {
		t.Fatal(err)
	}
	if err := snapshot.Write(afterPath, after); err != nil {
		t.Fatal(err)
	}
	code, err := Run([]string{"config", "diff", beforePath, afterPath}, "v-test", "commit", "build")
	if err != nil || code != api.ExitSuccess {
		t.Fatalf("Run(config diff) = (%d, %v), want success", code, err)
	}
}

func TestVersionRunsWithoutAuthenticationAndUsesBuildMetadata(t *testing.T) {
	t.Setenv("USM_API_KEY", "")
	t.Setenv("USM_LOCAL", "false")
	t.Setenv("USM_HOST", "")
	t.Setenv("USM_USERNAME", "")
	t.Setenv("USM_PASSWORD", "")
	code, err := Run([]string{"version"}, "v-test", "abc123", "2026-12-17")
	if err != nil || code != api.ExitSuccess {
		t.Fatalf("Run(version) = (%d, %v), want success", code, err)
	}
}

func TestHealthReportOmitsDeviceAddressesAndCountsOfflineDevices(t *testing.T) {
	report := buildNetworkHealthReport("site-1", "Office", []api.HealthStatus{{
		Subsystem: "wlan", Status: "ok", NumClient: 5,
	}}, []api.Device{{
		ID: "device-1", Name: "AP Lobby", Type: "uap", Model: "U6-Pro", Status: "OFFLINE",
		MACAddress: "aa:bb:cc:dd:ee:ff", IPAddress: "192.0.2.15",
	}})
	if report.Status != "degraded" || report.Summary.OfflineDevices != 1 || report.Summary.ConnectedClients != 5 {
		t.Fatalf("unexpected health summary: %#v", report.Summary)
	}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"aa:bb:cc:dd:ee:ff", "192.0.2.15"} {
		if strings.Contains(string(data), secret) {
			t.Fatalf("health report contains device address %q", secret)
		}
	}
}

func TestConfigSnapshotRunUsesPrivateOutput(t *testing.T) {
	mockClient := mocks.NewSiteManager(t)
	ctx := createTestContext(mockClient)
	mockClient.On("GetSite", "site-1").Return(&api.SiteResponse{Data: api.Site{ID: "site-1", Name: "Office"}}, nil)
	mockClient.On("ListNetworks", "site-1", 0, "").Return(&api.NetworksResponse{Data: []api.Network{{ID: "network-1", Name: "Staff"}}}, nil)
	mockClient.On("ListWLANs", "site-1", 0, "").Return(&api.WLANsResponse{Data: []api.WLAN{{ID: "wlan-1", Name: "Guest", Password: "secret-value"}}}, nil)

	path := t.TempDir() + "/snapshot.json"
	if err := (&ConfigSnapshotCmd{SiteID: "site-1", Output: path}).Run(ctx); err != nil {
		t.Fatalf("Run(snapshot): %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "secret-value") || strings.Contains(string(data), "password") {
		t.Fatalf("snapshot contains WLAN secret data: %s", data)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("snapshot permissions = %o, want 600", got)
	}
	mockClient.AssertExpectations(t)
}

func TestHealthReportDisconnectedSubsystemAndMissingData(t *testing.T) {
	report := buildNetworkHealthReport("id", "site", []api.HealthStatus{{Status: "ok", NumDisconnected: 1}}, nil)
	if report.Status != "degraded" || report.Subsystems[0].Disconnected != 1 {
		t.Fatalf("missed disconnection: %+v", report)
	}
	if empty := buildNetworkHealthReport("id", "site", nil, nil); empty.Status != "unknown" {
		t.Fatalf("empty report has status %s", empty.Status)
	}
}
