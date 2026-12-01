package engine

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rommapp/grout/core/firmware/host"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

func newNativeHost(t *testing.T) (host.Writable, string) {
	dir := t.TempDir()
	return host.OS(func(k string) string {
		if k == "GROUT_ROOT" {
			return dir
		}
		return ""
	}), dir
}

func put(t *testing.T, root, p, s string) {
	full := filepath.Join(root, filepath.FromSlash(p))
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(s), 0644); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, root, p string) string {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func memberNames(ms []savesync.Member) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.Name)
	}
	return out
}

func makeZip(t *testing.T, root string, entries map[string]string, order []string) string {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range order {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(entries[n]))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, "blob.zip")
	if err := os.WriteFile(p, buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNativeMembersWithClock(t *testing.T) {
	w, root := newNativeHost(t)
	put(t, root, "/saves/Game.srm", "s")
	put(t, root, "/saves/Game.rtc", "c")
	put(t, root, "/saves/Game.sav", "x")
	ms, err := NativeMembers(w, "/saves", "Game.srm")
	if err != nil {
		t.Fatal(err)
	}
	names := memberNames(ms)
	if !reflect.DeepEqual(names, []string{"Game.srm", "Game.rtc"}) || savesync.ShapeOf(names) != romm.ShapeMulti {
		t.Fatalf("%v", names)
	}
	rc, err := ms[1].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b := make([]byte, 4)
	n, _ := rc.Read(b)
	if string(b[:n]) != "c" {
		t.Fatalf("%q", b[:n])
	}
}

func TestNativeMembersFolder(t *testing.T) {
	w, root := newNativeHost(t)
	put(t, root, "/saves/Game/sub/b.bin", "b")
	put(t, root, "/saves/Game/a.bin", "a")
	ms, err := NativeMembers(w, "/saves", "Game")
	if err != nil {
		t.Fatal(err)
	}
	names := memberNames(ms)
	if !reflect.DeepEqual(names, []string{"Game/a.bin", "Game/sub/b.bin"}) || savesync.ShapeOf(names) != romm.ShapeFolder {
		t.Fatalf("%v", names)
	}
}

func TestNativeMembersAbsent(t *testing.T) {
	w, _ := newNativeHost(t)
	ms, err := NativeMembers(w, "/saves", "Game.srm")
	if err != nil || ms != nil {
		t.Fatalf("%v %v", ms, err)
	}
}

func TestWriteZipHashesAsMembers(t *testing.T) {
	w, root := newNativeHost(t)
	put(t, root, "/saves/Game.srm", "save")
	put(t, root, "/saves/Game.rtc", "clock")
	ms, err := NativeMembers(w, "/saves", "Game.srm")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteZip(&buf, ms); err != nil {
		t.Fatal(err)
	}
	got, err := savesync.HashBlob(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	unit, err := savesync.HashMembers(ms)
	if err != nil {
		t.Fatal(err)
	}
	if got != unit.Hashes {
		t.Fatalf("%v %v", got, unit.Hashes)
	}
}

func TestPlaceNativeSingle(t *testing.T) {
	w, root := newNativeHost(t)
	put(t, root, "/saves/Game.sav", "old")
	blob := filepath.Join(root, "blob")
	os.WriteFile(blob, []byte("new"), 0644)
	placed, err := PlaceNative(w, "/saves", "Game.sav", blob, romm.ShapeSingle)
	if err != nil {
		t.Fatal(err)
	}
	if get(t, root, "/saves/Game.sav") != "new" || !reflect.DeepEqual(placed, []string{"/saves/Game.sav"}) {
		t.Fatalf("%v", placed)
	}
}

func TestPlaceNativeSingleKeepsOrphanClock(t *testing.T) {
	w, root := newNativeHost(t)
	put(t, root, "/saves/Game.rtc", "clock")
	blob := filepath.Join(root, "blob")
	os.WriteFile(blob, []byte("new"), 0644)
	placed, err := PlaceNative(w, "/saves", "Game.sav", blob, romm.ShapeSingle)
	if err != nil {
		t.Fatal(err)
	}
	if get(t, root, "/saves/Game.rtc") != "clock" || !reflect.DeepEqual(placed, []string{"/saves/Game.sav"}) {
		t.Fatalf("%v", placed)
	}
}

func TestPlaceNativeMultiRenamesToLocator(t *testing.T) {
	w, root := newNativeHost(t)
	blob := makeZip(t, root, map[string]string{"Other.srm": "s", "Other.rtc": "c"}, []string{"Other.srm", "Other.rtc"})
	placed, err := PlaceNative(w, "/saves", "Game.sav", blob, romm.ShapeMulti)
	if err != nil {
		t.Fatal(err)
	}
	if get(t, root, "/saves/Game.sav") != "s" || get(t, root, "/saves/Game.rtc") != "c" {
		t.Fatal("content")
	}
	if !reflect.DeepEqual(placed, []string{"/saves/Game.sav", "/saves/Game.rtc"}) {
		t.Fatalf("%v", placed)
	}
}

func TestPlaceNativeFolderReplaces(t *testing.T) {
	w, root := newNativeHost(t)
	put(t, root, "/saves/Game/old.bin", "old")
	blob := makeZip(t, root, map[string]string{"Other/a.bin": "a", "Other/sub/b.bin": "b"}, []string{"Other/a.bin", "Other/sub/b.bin"})
	placed, err := PlaceNative(w, "/saves", "Game", blob, romm.ShapeFolder)
	if err != nil {
		t.Fatal(err)
	}
	if get(t, root, "/saves/Game/a.bin") != "a" || get(t, root, "/saves/Game/sub/b.bin") != "b" {
		t.Fatal("content")
	}
	if _, err := os.Stat(filepath.Join(root, "saves/Game/old.bin")); err == nil {
		t.Fatal("old file kept")
	}
	if !reflect.DeepEqual(placed, []string{"/saves/Game/a.bin", "/saves/Game/sub/b.bin"}) {
		t.Fatalf("%v", placed)
	}
	entries, _ := os.ReadDir(filepath.Join(root, "saves"))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".grout-") {
			t.Fatalf("leftover %s", e.Name())
		}
	}
}

func TestPlaceNativeRejectsTwoPrimaries(t *testing.T) {
	w, root := newNativeHost(t)
	put(t, root, "/saves/Game.sav", "old")
	blob := makeZip(t, root, map[string]string{"a.srm": "1", "b.srm": "2"}, []string{"a.srm", "b.srm"})
	placed, err := PlaceNative(w, "/saves", "Game.sav", blob, romm.ShapeMulti)
	if !errors.Is(err, ErrUnplaceable) || placed != nil {
		t.Fatalf("%v %v", placed, err)
	}
	if get(t, root, "/saves/Game.sav") != "old" {
		t.Fatal("old save changed")
	}
}

func TestPlaceNativeRejectsEscape(t *testing.T) {
	w, root := newNativeHost(t)
	blob := makeZip(t, root, map[string]string{"../x": "1"}, []string{"../x"})
	_, err := PlaceNative(w, "/saves", "Game", blob, romm.ShapeFolder)
	if !errors.Is(err, ErrUnplaceable) {
		t.Fatalf("%v", err)
	}
	blob = makeZip(t, root, map[string]string{"Game/../../x": "1", "Game/a": "2"}, []string{"Game/a", "Game/../../x"})
	_, err = PlaceNative(w, "/saves", "Game", blob, romm.ShapeFolder)
	if !errors.Is(err, ErrUnplaceable) {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "x")); err == nil {
		t.Fatal("escaped")
	}
}

func TestPlaceNativeRejectsOversize(t *testing.T) {
	old := maxEntryBytes
	maxEntryBytes = 4
	defer func() { maxEntryBytes = old }()
	w, root := newNativeHost(t)
	put(t, root, "/saves/Game.sav", "old")
	blob := filepath.Join(root, "blob")
	os.WriteFile(blob, []byte("0123456789"), 0644)
	placed, err := PlaceNative(w, "/saves", "Game.sav", blob, romm.ShapeSingle)
	if !errors.Is(err, ErrUnplaceable) || placed != nil {
		t.Fatalf("%v %v", placed, err)
	}
	if get(t, root, "/saves/Game.sav") != "old" {
		t.Fatal("old save changed")
	}
	zb := makeZip(t, root, map[string]string{"a.srm": "0123456789"}, []string{"a.srm"})
	_, err = PlaceNative(w, "/saves", "Game.sav", zb, romm.ShapeMulti)
	if !errors.Is(err, ErrUnplaceable) {
		t.Fatalf("%v", err)
	}
	if get(t, root, "/saves/Game.sav") != "old" {
		t.Fatal("old save changed")
	}
	entries, _ := os.ReadDir(filepath.Join(root, "saves"))
	if len(entries) != 1 {
		t.Fatalf("%d entries", len(entries))
	}
}

func TestPlaceNativeFolderFirstDownload(t *testing.T) {
	w, root := newNativeHost(t)
	blob := makeZip(t, root, map[string]string{"Other/a.bin": "a"}, []string{"Other/a.bin"})
	placed, err := PlaceNative(w, "/saves", "Game", blob, romm.ShapeFolder)
	if err != nil {
		t.Fatal(err)
	}
	if get(t, root, "/saves/Game/a.bin") != "a" || !reflect.DeepEqual(placed, []string{"/saves/Game/a.bin"}) {
		t.Fatalf("%v", placed)
	}
	entries, _ := os.ReadDir(filepath.Join(root, "saves"))
	if len(entries) != 1 {
		t.Fatalf("%d entries", len(entries))
	}
}

func TestNativeMembersStreamsFromWritable(t *testing.T) {
	w, root := newNativeHost(t)
	put(t, root, "/saves/Game.srm", "s")
	ms, err := NativeMembers(w, "/saves", "Game.srm")
	if err != nil {
		t.Fatal(err)
	}
	rc, err := ms[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	if _, ok := rc.(*os.File); !ok {
		t.Fatalf("%T", rc)
	}
}
