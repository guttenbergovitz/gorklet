// Command gorklet serves on-demand image transforms over HTTP.
//
//	gorklet [-config gorklet.toml] [-check]   serve (or validate with -check)
//	gorklet explain '<query>' [config]        show how a /load request resolves, no I/O
//	gorklet sign '<query>' [config]           print the sig for a raw query
//
// Secrets come from GORKLET_SIGNING_SECRET and GORKLET_CLEANUP_TOKEN, which
// override the file, so they need not be written into it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/guttenbergovitz/gorklet/internal/config"
	"github.com/guttenbergovitz/gorklet/internal/server"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const defaultConfig = "gorklet.toml"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "-version", "--version":
			fmt.Println("gorklet", version)
			os.Exit(0)
		case "explain":
			os.Exit(runExplain(os.Args[2:]))
		case "sign":
			os.Exit(runSign(os.Args[2:]))
		case "test-policy":
			os.Exit(runTestPolicy(os.Args[2:]))
		}
	}
	os.Exit(serve(os.Args[1:]))
}

func configPath(arg string) string {
	if arg != "" {
		return arg
	}
	if p := os.Getenv("GORKLET_CONFIG"); p != "" {
		return p
	}
	return defaultConfig
}

func serve(args []string) int {
	fs := flag.NewFlagSet("gorklet", flag.ContinueOnError)
	cfgFlag := fs.String("config", "", "path to gorklet.toml (default $GORKLET_CONFIG or gorklet.toml)")
	check := fs.Bool("check", false, "validate the configuration and exit")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg, err := config.Load(configPath(*cfgFlag))
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		return 1
	}
	setupLogging(cfg)

	if *check {
		if err = server.Validate(cfg); err != nil {
			slog.Error("check", "err", err)
			return 1
		}
		fmt.Printf("configuration valid: %s (bind=%s, presets=%d)\n", configPath(*cfgFlag), cfg.Server.Bind, len(cfg.Presets))
		return 0
	}
	srv, err := server.New(cfg)
	if err != nil {
		slog.Error("startup", "err", err)
		return 1
	}

	if cfg.MetricsExposed() {
		slog.Warn("metrics are served without metrics_token on a non-loopback address", "bind", cfg.Server.Bind)
	}
	sweepCtx, stopSweeps := context.WithCancel(context.Background())
	defer stopSweeps()
	go srv.RunSweeps(sweepCtx)

	// A transform may run for transform_deadline_secs once it holds a slot, so the write
	// window and the shutdown grace must outlast it. Otherwise shutdown cuts in-flight work.
	deadline := time.Duration(cfg.Limits.TransformDeadlineSecs) * time.Second
	httpSrv := &http.Server{
		Addr:              cfg.Server.Bind,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       120 * time.Second,
		WriteTimeout:      deadline + 60*time.Second,
	}
	errc := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", cfg.Server.Bind)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
		close(errc)
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errc:
		if err != nil {
			slog.Error("serve", "err", err)
			return 1
		}
	case <-stop:
	}
	ctx, cancel := context.WithTimeout(context.Background(), deadline+5*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(ctx); err != nil {
		slog.Error("shutdown", "err", err)
	}
	return 0
}

func setupLogging(cfg config.Config) {
	var h slog.Handler
	if cfg.Server.LogFormat == "json" {
		h = slog.NewJSONHandler(os.Stderr, nil)
	} else {
		h = slog.NewTextHandler(os.Stderr, nil)
	}
	slog.SetDefault(slog.New(h))
}
