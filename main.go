// RTSPtoRTMP pushes RTSP cameras to RTMP servers (YouTube, Twitch,
// Facebook, nginx-rtmp, mediamtx) without ffmpeg, and shows how each
// push is going on a status page.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/deepch/vdk/av/relay"

	"github.com/deepch/RTSPtoRTMP/internal/config"
	"github.com/deepch/RTSPtoRTMP/internal/push"
	"github.com/deepch/RTSPtoRTMP/internal/server"
)

//go:embed web
var webFS embed.FS

// version is set at build time: -ldflags "-X main.version=v1.2.3".
var version = "dev"

// errExit ends the program without an error (-version, -h).
var errExit = errors.New("exit")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stderr); err != nil && !errors.Is(err, errExit) {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string, stderr io.Writer) error {
	cfg, err := loadConfig(args, stderr)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	hub := relay.NewHub(ctx, relay.Options{})
	var streams []server.Stream
	var wg sync.WaitGroup
	for name, s := range cfg.Streams {
		err := hub.Add(name, relay.Config{
			URL:          s.URL,
			DisableAudio: s.Audio == config.AudioNone || s.Audio == config.AudioSilent,
			Debug:        s.Debug,
			UDP:          s.UDP,
			InsecureTLS:  s.InsecureTLS,
		})
		if err != nil {
			return err
		}
		st, _ := hub.Get(name)
		ss := server.Stream{Name: name, URL: s.URL, Audio: s.Audio, Relay: st}
		if len(s.Push) == 0 {
			log.Printf("stream %q: no push targets", name)
		}
		for _, u := range s.Push {
			p := push.New(name, st, u, push.Options{Audio: s.Audio, Logf: log.Printf})
			ss.Targets = append(ss.Targets, server.Target{URL: u, Pusher: p})
			wg.Go(func() { p.Run(ctx) })
		}
		streams = append(streams, ss)
	}

	web, _ := fs.Sub(webFS, "web")
	srv, err := server.New(streams, server.Options{
		CORSOrigins: cfg.Server.CrossOriginDomains,
		Web:         web,
	})
	if err != nil {
		return err
	}
	httpSrv := &http.Server{Addr: cfg.Server.HTTPPort, Handler: srv, ReadHeaderTimeout: 10 * time.Second}

	errc := make(chan error, 1)
	go func() { errc <- httpSrv.ListenAndServe() }()
	log.Printf("listening on %s, %d stream(s)", cfg.Server.HTTPPort, len(cfg.Streams))

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Print("shutting down")
	cancel()
	shutdownCtx, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	err = httpSrv.Shutdown(shutdownCtx)
	wg.Wait()
	hub.Wait()
	return err
}

// loadConfig reads -config, or starts with no streams (play by URL only)
// when the default config.json does not exist.
func loadConfig(args []string, stderr io.Writer) (*config.Config, error) {
	fl := flag.NewFlagSet("rtsptortmp", flag.ContinueOnError)
	fl.SetOutput(stderr)
	path := fl.String("config", "config.json", "path to the config file")
	listen := fl.String("listen", config.DefaultAddr, "HTTP listen address, used without a config file")
	showVersion := fl.Bool("version", false, "print the version and exit")
	if err := fl.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, errExit
		}
		return nil, err
	}
	if *showVersion {
		fmt.Println("rtsptortmp", version)
		return nil, errExit
	}
	log.Printf("rtsptortmp %s", version)
	explicit := false
	fl.Visit(func(f *flag.Flag) { explicit = explicit || f.Name == "config" })

	cfg, warnings, err := config.Load(*path)
	for _, w := range warnings {
		log.Print(w)
	}
	switch {
	case err == nil:
		return cfg, nil
	case explicit || !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	log.Printf("%s not found, using flags", *path)
	cfg = &config.Config{Server: config.Server{HTTPPort: *listen}}
	return cfg, cfg.Normalize()
}
