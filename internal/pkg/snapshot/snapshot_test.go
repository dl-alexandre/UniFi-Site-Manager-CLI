package snapshot

import (
	"os"
	"reflect"
	"runtime"
	"testing"
)

func TestWriteReadAndDiff(t *testing.T) {
	dir := t.TempDir()
	beforePath := dir + "/before.json"
	afterPath := dir + "/after.json"

	before := New("site-manager", "site-1", "Office")
	before.Configuration.Networks = []Network{{ID: "network-1", Name: "Staff", VLAN: 10}}
	after := New("site-manager", "site-1", "Office")
	after.Configuration.Networks = []Network{{ID: "network-1", Name: "Staff", VLAN: 20}}
	after.Configuration.WLANs = []WLAN{{ID: "wlan-1", Name: "Guest", SSID: "Guest", Enabled: true}}

	if err := Write(beforePath, before); err != nil {
		t.Fatalf("Write(before): %v", err)
	}
	if err := Write(afterPath, after); err != nil {
		t.Fatalf("Write(after): %v", err)
	}
	info, err := os.Stat(beforePath)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); runtime.GOOS != "windows" && got != 0o600 {
		t.Fatalf("snapshot permissions = %o, want 600", got)
	}

	loaded, err := Read(beforePath)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	changes, err := Diff(loaded, after)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	want := []Change{
		{Collection: "networks", ID: "network-1", Name: "Staff", Action: "modified", Fields: []string{"vlan"}},
		{Collection: "wireless_lans", ID: "wlan-1", Name: "Guest", Action: "added"},
	}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("Diff = %#v, want %#v", changes, want)
	}
}

func TestDiffRejectsDifferentSourcesOrSites(t *testing.T) {
	before := New("site-manager", "site-1", "Office")
	after := New("site-manager", "site-2", "Branch")
	if _, err := Diff(before, after); err == nil {
		t.Fatal("Diff should reject snapshots from different sites")
	}
}

func TestReadRejectsUnsupportedSchema(t *testing.T) {
	path := t.TempDir() + "/future.json"
	if err := os.WriteFile(path, []byte(`{"schema_version":99,"source":"site-manager","site":{"id":"site-1"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path); err == nil {
		t.Fatal("Read should reject an unknown schema version")
	}
}
