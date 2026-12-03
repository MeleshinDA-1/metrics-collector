package main

import (
	"cmp"
	"fmt"
	"log"

	"github.com/MeleshinDA-1/metrics-collector/internal/agent"
	"github.com/MeleshinDA-1/metrics-collector/internal/config"
)

var (
	buildVersion string
	buildDate    string
	buildCommit  string
)

func main() {
	fmt.Printf("Build version: %s\nBuild date: %s\nBuild commit: %s\n",
		cmp.Or(buildVersion, "N/A"), cmp.Or(buildDate, "N/A"), cmp.Or(buildCommit, "N/A"))

	agentConfig, err := config.ParseAgentConfig()
	if err != nil {
		log.Fatal(err)
	}

	if err := agent.Run(agentConfig); err != nil {
		log.Fatal(err)
	}
}
