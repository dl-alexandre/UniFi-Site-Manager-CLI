package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-resty/resty/v2"
)

func newLocalClientForTest(serverURL string) *LocalClient {
	return &LocalClient{
		httpClient: resty.New().SetBaseURL(serverURL),
		baseURL:    serverURL,
	}
}

func TestLocalClientListNetworksMapsControllerConfiguration(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proxy/network/api/s/default/rest/networkconf" {
			t.Fatalf("request path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"meta":{"rc":"ok"},"data":[{"_id":"net-1","name":"Staff","purpose":"corporate","site_id":"default","vlan_enabled":true,"vlan":10,"ip_subnet":"192.168.10.0/24","dhcpd_enabled":true,"dhcpd_start":"192.168.10.10","dhcpd_stop":"192.168.10.200","networkgroup":"LAN","domain_name":"corp.example"},{"_id":"net-2","name":"Guest"}]}`))
	}))
	defer server.Close()

	client := newLocalClientForTest(server.URL)
	resp, err := client.ListNetworks("", 1, "")
	if err != nil {
		t.Fatalf("ListNetworks: %v", err)
	}
	if resp.Code != "ok" || len(resp.Data) != 1 {
		t.Fatalf("unexpected response: %#v", resp)
	}
	network := resp.Data[0]
	if network.ID != "net-1" || network.Name != "Staff" || network.Subnet != "192.168.10.0/24" || !network.DHCPEnabled || network.VLAN != 10 {
		t.Fatalf("network mapping failed: %#v", network)
	}
}

func TestLocalClientGetSiteHealthMapsSubsystemCounters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proxy/network/api/s/default/stat/health" {
			t.Fatalf("request path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"meta":{"rc":"ok"},"data":[{"subsystem_health":[{"subsystem":"wlan","status":"ok","num_adopted":3,"num_disabled":1,"num_disconnected":2,"num_pending":1,"num_ap":3,"num_sta":12}]}]}`))
	}))
	defer server.Close()

	client := newLocalClientForTest(server.URL)
	resp, err := client.GetSiteHealth("")
	if err != nil {
		t.Fatalf("GetSiteHealth: %v", err)
	}
	if resp.Code != "ok" || len(resp.Data) != 1 {
		t.Fatalf("unexpected response: %#v", resp)
	}
	got := resp.Data[0]
	if got.Subsystem != "wlan" || got.NumDisconnected != 2 || got.NumPending != 1 || got.NumClient != 12 {
		t.Fatalf("health mapping failed: %#v", got)
	}
}

func TestLocalClientFlatHealthResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"meta":{"rc":"ok"},"data":[{"subsystem":"wlan","status":"ok","num_sta":7}]}`))
	}))
	defer server.Close()
	response, err := newLocalClientForTest(server.URL).GetSiteHealth("default")
	if err != nil || len(response.Data) != 1 || response.Data[0].NumClient != 7 {
		t.Fatalf("flat health: %+v, %v", response, err)
	}
}
