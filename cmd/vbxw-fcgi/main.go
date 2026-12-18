// vbxw-fcgi betreibt den gemeinsamen VBXW-Core als FastCGI-Responder.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"vbxc/cmd/internal/vbxwapp"
	"vbxc/vbxw/configfile"
	"vbxc/vbxw/fastcgi"
)

// Version wird beim Build gesetzt.
var Version = "dev"

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	flags := flag.NewFlagSet("vbxw-fcgi", flag.ContinueOnError)
	configPath := flags.String("config", configfile.DefaultName, "Konfigurationsdatei")
	version := flags.Bool("version", false, "Version anzeigen")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "vbxw-fcgi: unerwartete Argumente")
		return 2
	}
	if *version {
		fmt.Println("vbxw-fcgi " + Version)
		return 0
	}
	cfg, err := vbxwapp.LoadConfig(*configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "vbxw-fcgi:", err)
		return 1
	}
	logger, closer, err := vbxwapp.Logger(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "vbxw-fcgi:", err)
		return 1
	}
	defer closer.Close()
	slog.SetDefault(logger)
	site, err := vbxwapp.NewSite(cfg, logger)
	if err != nil {
		logger.Error("Site konnte nicht gestartet werden", "err", err)
		return 1
	}
	listener, err := net.FileListener(os.Stdin)
	if err != nil {
		logger.Error("FastCGI-Listener von stdin", "err", err)
		return 1
	}
	defer listener.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger.Info("FastCGI gestartet", "address", listener.Addr().String())
	if err := fastcgi.Serve(ctx, listener, site, cfg.ShutdownTimeout()); err != nil {
		logger.Error("FastCGI beendet mit Fehler", "err", err)
		return 1
	}
	return 0
}
