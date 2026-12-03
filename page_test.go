package grout

import (
	"testing"

	"github.com/rommapp/grout/core/config"
)

func TestGamePage(t *testing.T) {
	for _, root := range []string{"http://romm.local:8080", "http://romm.local:8080/"} {
		g := openTest(t)
		if err := g.SetHost(config.Host{RootURI: root, Token: "t"}); err != nil {
			t.Fatal(err)
		}
		got, err := g.GamePage(42)
		if err != nil {
			t.Fatal(err)
		}
		if got != "http://romm.local:8080/rom/42" {
			t.Fatalf("root %q: got %q", root, got)
		}
	}
}

func TestGamePageNoHost(t *testing.T) {
	_, err := openTest(t).GamePage(42)
	wantCode(t, err, CodeNotConfigured)
}
