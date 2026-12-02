package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/rommapp/grout"
	"github.com/rommapp/grout/api"
	"github.com/rommapp/grout/cli"
	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/ui"
	"github.com/rommapp/grout/version"

	_ "github.com/BrandonKowalski/certifiable"
)

func main() {
	os.Exit(run())
}

func run() int {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "grout:", err)
		return int(cli.ExitUsage)
	}
	fw, err := firmware.Active(os.Getenv)
	if err != nil {
		fw = ""
	}
	environ := map[string]string{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			environ[k] = v
		}
	}
	if len(os.Args) < 2 {
		return runUI(context.Background(), dir, fw, environ)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return int(cli.Run(ctx, cli.Env{Dir: dir, Stdout: os.Stdout, Stderr: os.Stderr, Firmware: fw, Environ: environ, Client: api.ClientSpec{Name: "grout", Version: version.Version}}, os.Args[1:]))
}

func runUI(ctx context.Context, dir, fw string, environ map[string]string) int {
	if fw == "" {
		fmt.Fprintln(os.Stderr, "grout: unknown firmware")
		return 1
	}
	g, err := grout.Open(ctx, grout.Options{
		DataDir:    dir,
		FirmwareID: fw,
		Env:        environ,
		Client:     grout.Client{Name: "grout", Version: version.Version},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "grout:", err)
		return 1
	}
	err = ui.Run(ctx, g)
	g.Close()
	if err != nil {
		fmt.Fprintln(os.Stderr, "grout:", err)
		return 1
	}
	return 0
}
