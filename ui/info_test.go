package ui

import (
	"errors"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/version"
)

func infoFacts(t *testing.T, s gaba.Section, want [][2]string) {
	t.Helper()
	if len(s.Metadata) != len(want) {
		t.Fatalf("section %q = %+v, want %v", s.Title, s.Metadata, want)
	}
	for i, w := range want {
		if s.Metadata[i].Label != w[0] || s.Metadata[i].Value != w[1] {
			t.Errorf("section %q row %d = %+v, want %v", s.Title, i, s.Metadata[i], w)
		}
	}
}

func TestInfoSections(t *testing.T) {
	build := version.BuildInfo{Version: "3.0.0", GitCommit: "abc123", BuildDate: "2026-12-01"}
	named := config.Host{RootURI: "https://romm.example", Username: "alice", TokenName: "handheld", TokenExpiresAt: "2999-01-01T00:00:00Z"}
	got := infoSections(build, "muOS", named, "4.9.0", "/tmp/qr.png")
	if len(got) != 3 {
		t.Fatalf("got %d sections", len(got))
	}
	if got[0].Title != "Grout" {
		t.Errorf("first title %q", got[0].Title)
	}
	infoFacts(t, got[0], [][2]string{{"Version", "3.0.0"}, {"Commit", "abc123"}, {"Build Date", "2026-12-01"}, {"Firmware", "muOS"}})
	if got[1].Title != "RomM" {
		t.Errorf("second title %q", got[1].Title)
	}
	infoFacts(t, got[1], [][2]string{{"Server", "https://romm.example"}, {"User", "alice"}, {"Token", "handheld"}, {"Expires", tokenExpiry(named.TokenExpiresAt)}, {"Version", "4.9.0"}})
	if got[2].Title != "GitHub Repository" || got[2].Type != gaba.SectionTypeImage || got[2].ImagePaths[0] != "/tmp/qr.png" {
		t.Errorf("last section %+v", got[2])
	}
}

func TestInfoSectionsUnnamedTokenAndUnknownVersion(t *testing.T) {
	host := config.Host{RootURI: "https://romm.example", Username: "alice"}
	got := infoSections(version.BuildInfo{}, "muOS", host, "", "")
	if len(got) != 2 {
		t.Fatalf("got %d sections, want 2 without a QR", len(got))
	}
	infoFacts(t, got[1], [][2]string{{"Server", "https://romm.example"}, {"User", "alice"}, {"Expires", "Never"}, {"Version", "Unknown"}})
}

func TestTokenExpiry(t *testing.T) {
	if got := tokenExpiry(""); got != "Never" {
		t.Errorf("empty = %q", got)
	}
	if got := tokenExpiry("not a date"); got != "not a date" {
		t.Errorf("unreadable = %q", got)
	}
	if got := tokenExpiry("2999-01-01T12:00:00Z"); len(got) != len("2006-01-02 15:04") {
		t.Errorf("parsed = %q", got)
	}
}

func TestInfoFooter(t *testing.T) {
	got := infoFooter()
	if len(got) != 2 || got[0].ButtonName != "B" || got[0].HelpText != "Back" || got[1].ButtonName != "X" || got[1].HelpText != "Sign out" {
		t.Fatalf("got %+v", got)
	}
}

func TestInfoServerVersion(t *testing.T) {
	tooOld := &grout.Error{Code: grout.CodeServerTooOld, Err: errors.New("too old")}
	unreachable := &grout.Error{Code: grout.CodeServerUnreachable, Err: errors.New("down")}
	cases := []struct {
		name string
		st   grout.Status
		err  error
		want string
	}{
		{"ok", grout.Status{ServerVersion: "4.9.0"}, nil, "4.9.0"},
		{"too old", grout.Status{ServerVersion: "4.8.0"}, tooOld, "4.8.0"},
		{"unreachable", grout.Status{}, unreachable, ""},
	}
	for _, c := range cases {
		if got := infoServerVersion(c.st, c.err); got != c.want {
			t.Errorf("%s = %q, want %q", c.name, got, c.want)
		}
	}
}
