package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/amiinnoriizade-lang/luxury-panell/internal/protocol/xray"
)

func main() {
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "xray installer must run as root")
		os.Exit(1)
	}
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: luxury-xray-install /absolute/path/to/xray")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if err := (xray.Installer{}).Install(ctx, os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "Xray installation failed:", err)
		os.Exit(1)
	}
	fmt.Println("Verified Xray core installed at", os.Args[1])
}
