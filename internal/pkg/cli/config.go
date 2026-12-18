package cli

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/dl-alexandre/UniFi-Site-Manager-CLI/internal/pkg/api"
	"github.com/dl-alexandre/UniFi-Site-Manager-CLI/internal/pkg/snapshot"
)

type ConfigCmd struct {
	Snapshot ConfigSnapshotCmd `cmd:"" help:"Save a secret-free configuration snapshot"`
	Diff     ConfigDiffCmd     `cmd:"" help:"Compare two saved snapshots offline"`
}

type ConfigSnapshotCmd struct {
	SiteID string `arg:"" help:"Site ID to capture"`
	Output string `short:"o" help:"Snapshot output path (written with mode 0600)" required:""`
}

func (c *ConfigSnapshotCmd) Run(ctx *CLIContext) error {
	if c.SiteID == "" {
		return &api.ValidationError{Message: "site ID is required"}
	}
	siteResp, err := ctx.Client.GetSite(c.SiteID)
	if err != nil {
		return fmt.Errorf("get site: %w", err)
	}

	networks, err := listAllNetworks(ctx.Client, c.SiteID)
	if err != nil {
		return fmt.Errorf("list networks: %w", err)
	}
	wlans, err := listAllWLANs(ctx.Client, c.SiteID)
	if err != nil {
		return fmt.Errorf("list wireless LANs: %w", err)
	}

	snapshotData := makeSiteManagerSnapshot(c.SiteID, siteResp.Data.Name, networks, wlans)
	if err := snapshot.Write(c.Output, snapshotData); err != nil {
		return err
	}
	fmt.Printf("Configuration snapshot saved to %s (%d networks, %d wireless LANs)\n",
		c.Output, len(snapshotData.Configuration.Networks), len(snapshotData.Configuration.WLANs))
	return nil
}

func makeSiteManagerSnapshot(siteID, siteName string, networks []api.Network, wlans []api.WLAN) snapshot.Snapshot {
	snapshotData := snapshot.New("site-manager", siteID, siteName)
	for _, network := range networks {
		snapshotData.Configuration.Networks = append(snapshotData.Configuration.Networks, snapshot.Network{
			ID: network.ID, Name: network.Name, Purpose: network.Purpose,
			VLANEnabled: network.VLANEnabled, VLAN: network.VLAN, Subnet: network.Subnet,
			GatewayIP: network.GatewayIP, DHCPStart: network.DHCPStart, DHCPStop: network.DHCPStop,
			DHCPEnabled: network.DHCPEnabled, NetworkGroup: network.NetworkGroup,
			DomainName: network.DomainName,
		})
	}
	for _, wlan := range wlans {
		// The snapshot model intentionally has no password, RADIUS secret, or client list.
		snapshotData.Configuration.WLANs = append(snapshotData.Configuration.WLANs, snapshot.WLAN{
			ID: wlan.ID, Name: wlan.Name, SSID: wlan.SSID, Security: wlan.Security,
			Enabled: wlan.Enabled, Hidden: wlan.Hidden, VLANEnabled: wlan.VLANEnabled,
			VLAN: wlan.VLAN, Band: wlan.Band, PMFMode: wlan.PMFMode,
			WPA3Support: wlan.WPA3Support, WPA3Transition: wlan.WPA3Transition,
			GroupRekey: wlan.GroupRekey, BSSTransition: wlan.BSSTransition,
			ProxyARP: wlan.ProxyARP, UAPSDEnabled: wlan.UapsdEnabled,
			MinimumDataRate: wlan.MinimumDataRate,
		})
	}
	sort.Slice(snapshotData.Configuration.Networks, func(i, j int) bool {
		return snapshotData.Configuration.Networks[i].ID < snapshotData.Configuration.Networks[j].ID
	})
	sort.Slice(snapshotData.Configuration.WLANs, func(i, j int) bool {
		return snapshotData.Configuration.WLANs[i].ID < snapshotData.Configuration.WLANs[j].ID
	})

	return snapshotData
}

func listAllNetworks(client api.SiteManager, siteID string) ([]api.Network, error) {
	items := make([]api.Network, 0)
	nextToken := ""
	seen := map[string]bool{}
	for {
		resp, err := client.ListNetworks(siteID, 0, nextToken)
		if err != nil {
			return nil, err
		}
		items = append(items, resp.Data...)
		nextToken = resp.NextToken
		if nextToken == "" {
			return items, nil
		}
		if seen[nextToken] {
			return nil, fmt.Errorf("network pagination repeated token %q", nextToken)
		}
		seen[nextToken] = true
	}
}

func listAllWLANs(client api.SiteManager, siteID string) ([]api.WLAN, error) {
	items := make([]api.WLAN, 0)
	nextToken := ""
	seen := map[string]bool{}
	for {
		resp, err := client.ListWLANs(siteID, 0, nextToken)
		if err != nil {
			return nil, err
		}
		items = append(items, resp.Data...)
		nextToken = resp.NextToken
		if nextToken == "" {
			return items, nil
		}
		if seen[nextToken] {
			return nil, fmt.Errorf("wireless LAN pagination repeated token %q", nextToken)
		}
		seen[nextToken] = true
	}
}

type ConfigDiffCmd struct {
	Before string `arg:"" help:"Earlier snapshot file"`
	After  string `arg:"" help:"Later snapshot file"`
}

// Run reads local files only and intentionally does not need a Site Manager API client.
func (c *ConfigDiffCmd) Run(ctx *CLIContext) error {
	before, err := snapshot.Read(c.Before)
	if err != nil {
		return err
	}
	after, err := snapshot.Read(c.After)
	if err != nil {
		return err
	}
	changes, err := snapshot.Diff(before, after)
	if err != nil {
		return err
	}
	if ctx.Format == "json" {
		data, err := json.MarshalIndent(changes, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(data))
		return nil
	}
	if len(changes) == 0 {
		fmt.Println("No configuration changes.")
		return nil
	}
	fmt.Printf("Configuration changes for %s (%d)\n", after.Site.Name, len(changes))
	for _, change := range changes {
		label := change.ID
		if change.Name != "" {
			label = fmt.Sprintf("%s (%s)", change.Name, change.ID)
		}
		if len(change.Fields) > 0 {
			fmt.Printf("%-8s %-14s %-40s fields: %v\n", change.Action, change.Collection, label, change.Fields)
		} else {
			fmt.Printf("%-8s %-14s %s\n", change.Action, change.Collection, label)
		}
	}
	return nil
}
