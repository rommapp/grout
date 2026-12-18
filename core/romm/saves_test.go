package romm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestSavesBatchesRomIDs(t *testing.T) {
	var mu sync.Mutex
	var counts []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path != "/api/saves" {
			t.Errorf("path=%s", r.URL.Path)
		}
		counts = append(counts, len(r.URL.Query()["rom_ids"]))
		w.Write([]byte(`[{"id":1,"rom_id":2,"file_name":"a.sav","emulator":"mgba","file_size_bytes":10,"created_at":"2025-01-01T00:00:00Z","updated_at":"2025-01-02T00:00:00Z"}]`))
	}))
	defer srv.Close()
	ids := make([]int, 501)
	for i := range ids {
		ids[i] = i + 1
	}
	out, err := New(Options{BaseURL: srv.URL}).Saves(context.Background(), ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(counts) != 2 || counts[0] != 500 || counts[1] != 1 {
		t.Fatalf("counts=%v", counts)
	}
	if len(out) != 2 || out[0].FileName != "a.sav" || out[0].FileSizeBytes != 10 || out[0].UpdatedAt.IsZero() {
		t.Fatalf("out=%+v", out)
	}
}

func TestSavesEmptyIDsNoRequest(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	defer srv.Close()
	out, err := New(Options{BaseURL: srv.URL}).Saves(context.Background(), nil)
	if err != nil || out != nil || called {
		t.Fatalf("out=%v err=%v called=%v", out, err, called)
	}
}
