// Command fdi-edge is the FDI IIoT edge gateway.
//
// Usage:
//
//	fdi-edge --config /etc/fdi/gateway.yaml
//
// See edge/README.md for full documentation.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/rs/zerolog"

	"github.com/fdi-iiot/edge/internal/config"
	"github.com/fdi-iiot/edge/internal/manager"
	"github.com/fdi-iiot/edge/internal/telemetry"
)

// Populated at build time via -ldflags.
var (
	version   = "dev"
	commit    = "unknown"
	buildDate = "unknown"
)

func main() {
	var (
		configPath   = flag.String("config", envOr("FDI_CONFIG", "/etc/fdi/gateway.yaml"), "path to config file")
		logLevel     = flag.String("log-level", envOr("FDI_LOG_LEVEL", "info"), "log level: trace|debug|info|warn|error")
		showVersion  = flag.Bool("version", false, "print version and exit")
	)
	flag.Parse()

	if *showVersion {
		fmt.Printf("fdi-edge %s (commit %s, built %s)\n", version, commit, buildDate)
		return
	}

	log := newLogger(*logLevel)
	log.Info().Str("version", version).Str("commit", commit).Str("built", buildDate).Msg("fdi-edge starting")
	telemetry.BuildInfo.WithLabelValues(version, commit).Set(1)

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatal().Err(err).Str("path", *configPath).Msg("load config")
	}
	log.Info().
		Str("gateway", cfg.Gateway.ID).
		Str("tenant", cfg.Gateway.Tenant).
		Int("sources", len(cfg.Sources)).
		Msg("config loaded")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	mgr, err := manager.New(cfg, log)
	if err != nil {
		log.Fatal().Err(err).Msg("manager init")
	}

	runCtx, runCancel := context.WithCancel(ctx)
	defer runCancel()

	if err := mgr.Run(runCtx); err != nil && !errors.Is(err, context.Canceled) {
		log.Error().Err(err).Msg("manager exited with error")
		// Give buffered samples a moment to flush before exit.
		time.Sleep(time.Second)
		os.Exit(1)
	}
	log.Info().Msg("fdi-edge stopped cleanly")
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func newLogger(level string) zerolog.Logger {
	lvl, err := zerolog.ParseLevel(strings.ToLower(level))
	if err != nil {
		lvl = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(lvl)
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnixMs
	return zerolog.New(os.Stdout).With().Timestamp().Logger()
}
