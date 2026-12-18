package main

import (
	"os"

	"github.com/dl-alexandre/UniFi-Site-Manager-CLI/internal/cli"
	fleetcmd "github.com/dl-alexandre/UniFi-Site-Manager-CLI/internal/fleetcmd"
	pkgcli "github.com/dl-alexandre/UniFi-Site-Manager-CLI/internal/pkg/cli"
	cliver "github.com/dl-alexandre/cli-tools/version"
)

var (
	version   = "dev"
	gitCommit = "unknown"
	buildTime = "unknown"
)

func main() {
	(fleetcmd.Config{
		Name: "usm", Version: version, Repository: "dl-alexandre/UniFi-Site-Manager-CLI",
		Model:       func() any { return &pkgcli.RootCmd{} },
		Credentials: [][]string{{"USM_API_KEY"}, {"USM_HOST", "USM_USERNAME", "USM_PASSWORD"}},
	}).Start()

	// Set version info in cli-tools
	cliver.Version = version
	cliver.GitCommit = gitCommit
	cliver.BuildTime = buildTime
	cliver.BinaryName = "usm"

	// Perform automatic update check in background (non-blocking)
	cli.AutoUpdateCheck(version)

	exitCode, err := pkgcli.Run(os.Args[1:], version, gitCommit, buildTime)
	if err != nil {
		fleetcmd.Report(err, fleetcmd.MachineOutput(os.Args[1:], true))
	}
	os.Exit(exitCode)
}
