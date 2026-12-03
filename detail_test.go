package grout

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/test/fakeromm"
)

func TestGameDetailMissing(t *testing.T) {
	g := connected(t, gbaServer(t))
	_, err := g.GameDetail(context.Background(), 99)
	wantCode(t, err, CodeBadRequest)
	if !errors.Is(err, ErrGameNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestGameDetailAfterRefresh(t *testing.T) {
	g := connected(t, gbaServer(t))
	ctx := context.Background()
	if _, err := g.Refresh(ctx, RefreshOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	d, err := g.GameDetail(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != 1 || d.PlatformName != "Game Boy Advance" {
		t.Fatalf("detail = %+v", d)
	}
}

func TestLibraryReadyFalseBeforeRefresh(t *testing.T) {
	g := connected(t, gbaServer(t))
	ok, err := g.LibraryReady(context.Background())
	if err != nil || ok {
		t.Fatalf("ready = %v, %v", ok, err)
	}
}

func TestLibraryReadyAfterEmptyRefresh(t *testing.T) {
	srv := fakeromm.New(t)
	srv.Platforms = []romm.Platform{{ID: 1, Slug: "gba", FSSlug: "gba", Name: "Game Boy Advance", UpdatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}}
	g := connected(t, srv)
	ctx := context.Background()
	if _, err := g.Refresh(ctx, RefreshOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	ok, err := g.LibraryReady(ctx)
	if err != nil || !ok {
		t.Fatalf("ready = %v, %v", ok, err)
	}
}

func TestLibraryReadyFalseAfterFailedRefresh(t *testing.T) {
	srv := gbaServer(t)
	g := connected(t, srv)
	srv.Close()
	if _, err := g.Refresh(context.Background(), RefreshOptions{}, nil); err == nil {
		t.Fatal("refresh against a closed server succeeded")
	}
	ok, err := g.LibraryReady(context.Background())
	if err != nil || ok {
		t.Fatalf("ready = %v, %v", ok, err)
	}
}
