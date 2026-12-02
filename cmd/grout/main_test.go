package main

import (
	"context"
	"net/http"
	"testing"
)

func TestEmbeddedRootCAsInstalled(t *testing.T) {
	tr := http.DefaultTransport.(*http.Transport)
	if tr.TLSClientConfig == nil || tr.TLSClientConfig.RootCAs == nil {
		t.Fatal("no embedded root CA pool on the default transport")
	}
}

func TestRunUIUnknownFirmwareFails(t *testing.T) {
	if got := runUI(context.Background(), t.TempDir(), "", nil); got != 1 {
		t.Fatalf("runUI = %d, want 1", got)
	}
}
