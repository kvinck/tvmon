// Command tvmon monitors ATSC 1.0 and 3.0 reception through an HDHomeRun
// tuner and serves a web dashboard.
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
	"strconv"
	"strings"
	"syscall"
	"time"

	"tvmon/internal/hdhr"
	"tvmon/internal/monitor"
	"tvmon/internal/store"
	"tvmon/internal/watch"
	"tvmon/internal/web"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	device := flag.String("device", "", "HDHomeRun IP address or hostname (required)")
	listen := flag.String("listen", ":8080", "HTTP listen address")
	dbPath := flag.String("db", "tvmon.db", "SQLite database path")
	interval := flag.Duration("interval", 15*time.Minute, "pause between surveys of all transmitters")
	dwell := flag.Duration("dwell", 5*time.Second, "measurement time per transmitter in a survey")
	ffmpeg := flag.String("ffmpeg", "ffmpeg", "ffmpeg executable for watching channels in the browser")
	atsc3Tuners := flag.String("atsc3-tuners", "0,1", "comma-separated tuner indexes that support ATSC 3.0 (FLEX 4K: 0,1)")
	reserve1 := flag.Int("reserve-atsc1", 0, "idle tuners able to receive ATSC 1.0 that scans and surveys leave for other clients")
	reserve3 := flag.Int("reserve-atsc3", 0, "idle ATSC 3.0 tuners that scans and surveys leave for other clients")
	flag.Parse()
	if *device == "" {
		flag.Usage()
		return errors.New("-device is required")
	}
	atsc3, err := parseTunerList(*atsc3Tuners)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dev := hdhr.NewDevice(*device)
	defer dev.Close()
	info, err := dev.Discover(ctx)
	if err != nil {
		return fmt.Errorf("contact HDHomeRun at %s: %w", *device, err)
	}
	slog.Info("device", "model", info.ModelNumber, "id", info.DeviceID, "firmware", info.FirmwareVersion, "tuners", info.TunerCount)
	if err := checkReserve(*reserve1, *reserve3, info.TunerCount, atsc3); err != nil {
		return err
	}

	st, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer st.Close()

	mon := monitor.New(dev, st, monitor.Config{
		TunerCount:   info.TunerCount,
		ATSC3Tuners:  atsc3,
		Interval:     *interval,
		Dwell:        *dwell,
		ReserveATSC1: *reserve1,
		ReserveATSC3: *reserve3,
	})
	monDone := make(chan struct{})
	go func() {
		defer close(monDone)
		mon.Run(ctx)
	}()

	watcher := watch.New(ctx, *ffmpeg)
	srv := &http.Server{Addr: *listen, Handler: web.Handler(dev, st, mon, watcher), ReadHeaderTimeout: 10 * time.Second}
	srvErr := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", *listen)
		srvErr <- srv.ListenAndServe()
	}()

	select {
	case err = <-srvErr:
		stop()
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(shutdownCtx)
	// Release every tuner this process locked before exiting.
	watcher.Stop()
	mon.StopAim()
	<-monDone
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func parseTunerList(s string) ([]int, error) {
	var out []int
	for f := range strings.SplitSeq(s, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		n, err := strconv.Atoi(f)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("invalid tuner index %q", f)
		}
		out = append(out, n)
	}
	return out, nil
}

// checkReserve rejects reserves that would leave no tuner at all for scans
// and surveys, or that ask for more ATSC 3.0 tuners than the device has.
func checkReserve(reserve1, reserve3, tunerCount int, atsc3 []int) error {
	if reserve1 < 0 || reserve3 < 0 {
		return errors.New("-reserve-atsc1 and -reserve-atsc3 must not be negative")
	}
	if reserve1 >= tunerCount {
		return fmt.Errorf("-reserve-atsc1 %d leaves none of the device's %d tuners for scans and surveys", reserve1, tunerCount)
	}
	if reserve3 > len(atsc3) {
		return fmt.Errorf("-reserve-atsc3 %d exceeds the %d ATSC 3.0 tuners", reserve3, len(atsc3))
	}
	return nil
}
