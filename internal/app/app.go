// internal/app/app.go
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/abdihaikal/snackbox/internal/cloud"
	"github.com/abdihaikal/snackbox/internal/deviceclient"
	"github.com/abdihaikal/snackbox/internal/httpapi"
	"github.com/abdihaikal/snackbox/internal/scenario"
	"github.com/abdihaikal/snackbox/internal/simulator"
	"github.com/gofrs/flock"
)

func Run() error {
	cfg, err := readConfig()
	if err != nil {
		return err
	}

	dir, port, interval := cfg.dir, cfg.port, cfg.interval

	sc, err := scenario.Load(cfg.scenarioFile)
	if err != nil {
		return fmt.Errorf("load scenario: %w", err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	lock := flock.New(filepath.Join(dir, ".lock"))

	locked, err := lock.TryLock()
	if err != nil {
		return fmt.Errorf("failed to acquire lock: %w", err)
	}
	if !locked {
		return errors.New("data directory already in use")
	}
	defer lock.Unlock()

	if _, statErr := os.Stat(filepath.Join(dir, "cloud.json")); errors.Is(statErr, os.ErrNotExist) {
		edges, globErr := filepath.Glob(filepath.Join(dir, "SB-*.json"))
		if globErr != nil {
			return globErr
		}
		if len(edges) > 0 {
			return errors.New("cloud snapshot missing but edge files exist; restore complete directory or start a new demo")
		}
	} else if statErr != nil {
		return statErr
	}

	c, err := cloud.Open(dir, sc.InitialState(time.Now()))
	if err != nil {
		return err
	}

	tokens, err := deviceclient.NewTokens(sc.IDs())
	if err != nil {
		return err
	}

	private, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer private.Close()

	sim, err := simulator.Open(dir, c, deviceclient.New("http://"+private.Addr().String(), tokens), sc)
	if err != nil {
		return err
	}

	public, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return err
	}
	defer public.Close()

	internal, external := server(httpapi.Private(c, tokens)), server(httpapi.Public(c, sim))
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	errs := make(chan error, 2)
	go func() { errs <- internal.Serve(private) }()
	go func() { errs <- external.Serve(public) }()

	finished := make(chan error, 1)
	go func() { finished <- sim.Run(ctx, interval) }()

	slog.Info("demo listening", "port", port, "tick_interval", interval, "data_dir", dir)

	var failure error

	select {
	case <-ctx.Done():
	case err = <-errs:
		failure = err
	case err = <-finished:
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("simulation halted", "error", err)
			failure = err
		} else {
			slog.Info("scenario finished; dashboard retained")
			select {
			case <-ctx.Done():
			case failure = <-errs:
			}
		}
		finished = nil
	}
	cancel()

	shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()

	if err := external.Shutdown(shutdown); err != nil {
		failure = errors.Join(failure, err)
	}

	if err := internal.Shutdown(shutdown); err != nil {
		failure = errors.Join(failure, err)
	}

	if finished != nil {
		select {
		case <-finished:
		case <-shutdown.Done():
			failure = errors.Join(failure, shutdown.Err())
		}
	}

	return failure
}
