package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"yartc/internal/callapp"
	"yartc/station/dashboard"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "STATION_ERROR", e)
		os.Exit(1)
	}
}
func run() error {
	dir := flag.String("data", "", "private writable station data directory")
	setup := flag.String("setup", "", "initialize from private dashboard JSON")
	renew := flag.Bool("renew-cert", false, "replace local TLS certificate; service must be stopped")
	uid := flag.Int("drop-uid", 0, "drop root before listening")
	flag.Parse()
	if *dir == "" {
		return fmt.Errorf("--data is required")
	}
	if *renew {
		return dashboard.RenewCertificate(*dir)
	}
	if *setup != "" {
		b, e := os.ReadFile(*setup)
		if e != nil || len(b) > 131072 {
			return fmt.Errorf("setup unavailable")
		}
		var c dashboard.Config
		if json.Unmarshal(b, &c) != nil {
			return fmt.Errorf("invalid setup")
		}
		_, e = dashboard.Setup(*dir, c)
		if e != nil {
			return e
		}
		fmt.Println("Initialized. Initial password:", filepath.Join(*dir, "admin-password.txt"))
		return nil
	}
	if *uid != 0 {
		if e := callapp.DropPrivileges(*uid); e != nil {
			return e
		}
	}
	server, e := dashboard.New(*dir)
	if e != nil {
		return e
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	fmt.Println("STATION_DASHBOARD_READY")
	return server.Serve(ctx)
}
