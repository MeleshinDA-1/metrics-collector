package main

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"os/signal"
	"syscall"

	"github.com/MeleshinDA-1/metrics-collector/internal/config"
	"github.com/MeleshinDA-1/metrics-collector/internal/server"
)

var (
	buildVersion string
	buildDate    string
	buildCommit  string
)

func main() {
	fmt.Printf("Build version: %s\nBuild date: %s\nBuild commit: %s\n",
		cmp.Or(buildVersion, "N/A"), cmp.Or(buildDate, "N/A"), cmp.Or(buildCommit, "N/A"))

	serverConfig, err := config.ParseServerConfig()
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	defer stop()

	if err := server.Run(ctx, serverConfig); err != nil {
		log.Fatal(err)
	}
}
