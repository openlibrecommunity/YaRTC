package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
	"yartc/internal/callapp"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Println("CALL_ERROR", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) >= 2 && args[0] == "vpn" {
		return runVPN(ctx, args[1], args[2:])
	}
	if len(args) >= 1 && args[0] == "proxy" {
		return runProxy(ctx, args[1:])
	}
	return callapp.Run(ctx, args)
}

func runProxy(ctx context.Context, args []string) error {
	var path string
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--config" {
			path = args[i+1]
		}
	}
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil || len(b) > 65536 {
			return fmt.Errorf("private config unavailable")
		}
		ctx = callapp.WithConfig(ctx, b)
	}
	fmt.Println("PROXY_MODE_READY")
	for ctx.Err() == nil {
		if err := callapp.Run(ctx, args); err != nil && ctx.Err() == nil {
			fmt.Println("CALL_RECONNECTING")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(3 * time.Second):
		}
	}
	return nil
}
