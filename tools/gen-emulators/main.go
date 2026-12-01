package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	binding "github.com/rommforge/argosy-sigil/bindings/go"

	"github.com/rommapp/grout/core/firmware"
)

const (
	defaultOut   = "core/firmware/emulators.toml"
	libretroRepo = "github.com/libretro/libretro-core-info"
	sigilDir     = "third_party/argosy-sigil"
	infoSuffix   = "_libretro.info"
)

func main() {
	check := flag.Bool("check", false, "fail when the sigil layouts in the output file are stale")
	cores := flag.String("cores", "", "libretro-core-info checkout to read core names from")
	ref := flag.String("ref", "", "libretro-core-info commit the checkout is at")
	sigilRef := flag.String("sigil-ref", "", "sigil commit, 7 characters")
	out := flag.String("out", defaultOut, "output file")
	flag.Parse()
	if err := run(*check, *cores, *ref, *sigilRef, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(check bool, cores, ref, sigilRef, out string) error {
	existing, err := os.ReadFile(out)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	current, err := firmware.DecodeCatalog(existing)
	if err != nil {
		return err
	}
	layouts, err := layoutIDs()
	if err != nil {
		return err
	}
	readme, err := os.ReadFile(filepath.Join(sigilDir, "docs", "platforms", "README.md"))
	if err != nil {
		return err
	}
	standalone := standaloneIDs(readme)
	if check {
		if !slices.Equal(current.Layouts, layouts) || !slices.Equal(current.StandaloneIDs, standalone) {
			return fmt.Errorf("%s is stale; run: go run ./tools/gen-emulators -sigil-ref <commit>", out)
		}
		return nil
	}
	next := current
	next.Layouts = layouts
	next.StandaloneIDs = standalone
	if sigilRef != "" {
		next.SigilRef = sigilRef
	}
	if cores != "" {
		if ref == "" {
			return fmt.Errorf("-cores needs -ref")
		}
		m, err := coresFrom(cores)
		if err != nil {
			return err
		}
		next.Cores = m
		next.LibretroRepo = libretroRepo
		next.LibretroRef = ref
	}
	return os.WriteFile(out, []byte(render(next)), 0o644)
}

func layoutIDs() ([]string, error) {
	layouts, err := binding.Layouts("")
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(layouts))
	for _, l := range layouts {
		ids = append(ids, l.ID)
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

func coresFrom(dir string) (map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), infoSuffix)
		if !ok || e.IsDir() || name == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		if corename, ok := infoValue(data, "corename"); ok {
			out[name] = corename
		}
	}
	return out, nil
}

func infoValue(data []byte, key string) (string, bool) {
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		k, v, ok := strings.Cut(s.Text(), "=")
		if !ok || strings.TrimSpace(k) != key {
			continue
		}
		v = strings.TrimSpace(v)
		if u, err := strconv.Unquote(v); err == nil {
			v = u
		}
		return v, v != ""
	}
	return "", false
}

var standaloneRow = regexp.MustCompile("(?m)^\\| `([a-z0-9_]+)` \\|.*\\| standalone \\|$")

func standaloneIDs(readme []byte) []string {
	var ids []string
	for _, m := range standaloneRow.FindAllSubmatch(readme, -1) {
		ids = append(ids, string(m[1]))
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func render(c firmware.Catalog) string {
	var b strings.Builder
	b.WriteString("[sigil]\n")
	fmt.Fprintf(&b, "ref = %s\n", strconv.Quote(c.SigilRef))
	b.WriteString("layouts = [\n")
	layouts := slices.Clone(c.Layouts)
	slices.Sort(layouts)
	for _, id := range layouts {
		fmt.Fprintf(&b, "  %s,\n", strconv.Quote(id))
	}
	b.WriteString("]\nstandalone = [\n")
	for _, id := range c.StandaloneIDs {
		fmt.Fprintf(&b, "  %s,\n", strconv.Quote(id))
	}
	b.WriteString("]\n\n[libretro]\n")
	fmt.Fprintf(&b, "repo = %s\n", strconv.Quote(c.LibretroRepo))
	fmt.Fprintf(&b, "ref = %s\n\n[libretro.cores]\n", strconv.Quote(c.LibretroRef))
	keys := make([]string, 0, len(c.Cores))
	for k := range c.Cores {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "%s = %s\n", strconv.Quote(k), strconv.Quote(c.Cores[k]))
	}
	return b.String()
}
