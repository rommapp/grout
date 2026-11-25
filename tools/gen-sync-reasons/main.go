package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rommapp/grout/core/savesync"
)

const (
	defaultOut = "docs/contributing/sync-reasons.md"
	intro      = "Every save sync decision returns one of these reason codes."
)

func main() {
	check := flag.Bool("check", false, "fail when the output file is stale")
	out := flag.String("out", defaultOut, "output file")
	flag.Parse()
	if err := run(*check, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(check bool, out string) error {
	content := render()
	if check {
		existing, err := os.ReadFile(out)
		if err != nil || !bytes.Equal(existing, []byte(content)) {
			return fmt.Errorf("%s is stale; run: go run ./tools/gen-sync-reasons", out)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	return os.WriteFile(out, []byte(content), 0o644)
}

func render() string {
	var b strings.Builder
	b.WriteString("# Sync reason codes\n\n")
	b.WriteString(intro + "\n")
	for _, a := range savesync.Actions() {
		var rows []string
		for _, r := range savesync.Reasons() {
			if r.Action() == a {
				rows = append(rows, fmt.Sprintf("| `%s` | %s |", r, r.Description()))
			}
		}
		if len(rows) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## %s\n\n| Code | Meaning |\n|---|---|\n", a)
		b.WriteString(strings.Join(rows, "\n") + "\n")
	}
	return b.String()
}
