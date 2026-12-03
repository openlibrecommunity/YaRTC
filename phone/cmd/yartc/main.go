package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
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
	return callapp.Run(ctx, args)
}
