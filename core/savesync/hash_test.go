package savesync

import (
	"archive/zip"
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/rommapp/grout/core/romm"
)

func mem(name, data string) Member {
	return Member{Name: name, Open: func() (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(data)), nil
	}}
}

func md5hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func zipBytes(t *testing.T, entries [][2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range entries {
		f, err := w.Create(e[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(e[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestHashMembersComposite(t *testing.T) {
	u, err := HashMembers([]Member{mem("save.sram", "abc"), mem("clock.rtc", "x")})
	if err != nil {
		t.Fatal(err)
	}
	if u.Shape != romm.ShapeMulti || u.Hashes.Content != "96cf2f4aa4cff4a47e01cc25e355c5a6" ||
		u.Hashes.Identity != "900150983cd24fb0d6963f7d28e17f72" {
		t.Fatalf("%+v", u)
	}
}

func TestHashMembersSingle(t *testing.T) {
	u, err := HashMembers([]Member{mem("Game.srm", "abc")})
	if err != nil {
		t.Fatal(err)
	}
	if u.Shape != romm.ShapeSingle || u.Hashes.Content != "900150983cd24fb0d6963f7d28e17f72" ||
		u.Hashes.Identity != "900150983cd24fb0d6963f7d28e17f72" {
		t.Fatalf("%+v", u)
	}
}

func TestHashMembersEmptyFile(t *testing.T) {
	u, err := HashMembers([]Member{mem("Game.srm", "")})
	if err != nil {
		t.Fatal(err)
	}
	if u.Hashes.Content != "d41d8cd98f00b204e9800998ecf8427e" || u.Hashes.Identity != "d41d8cd98f00b204e9800998ecf8427e" {
		t.Fatalf("%+v", u)
	}
}

func TestCompositeSortsByteOrder(t *testing.T) {
	u, err := HashMembers([]Member{mem("a.srm", "x"), mem("B.srm", "abc")})
	if err != nil {
		t.Fatal(err)
	}
	if u.Hashes.Content != "717507852736eb07aa364e48d38e07bd" {
		t.Fatalf("%+v", u)
	}
}

func TestIdentityWithOnlyClockMembers(t *testing.T) {
	u, err := HashMembers([]Member{mem("a.rtc", "1"), mem("b.rtc", "2")})
	if err != nil {
		t.Fatal(err)
	}
	if u.Hashes.Identity != "d41d8cd98f00b204e9800998ecf8427e" {
		t.Fatalf("%+v", u)
	}
}

func TestIdentityClockSuffixIsCaseSensitive(t *testing.T) {
	u, err := HashMembers([]Member{mem("save.sram", "abc"), mem("clock.RTC", "x")})
	if err != nil {
		t.Fatal(err)
	}
	if u.Hashes.Identity != u.Hashes.Content {
		t.Fatalf("%+v", u)
	}
}

func TestShapeOf(t *testing.T) {
	cases := map[string]romm.SaveShape{
		"Game.srm":                     romm.ShapeSingle,
		"Game.srm|Game.rtc":            romm.ShapeMulti,
		"SLUS-20152/data.bin":          romm.ShapeFolder,
		"Game.srm|SLUS-20152/icon.sys": romm.ShapeFolder,
	}
	for names, want := range cases {
		if got := ShapeOf(strings.Split(names, "|")); got != want {
			t.Errorf("%s: got %s want %s", names, got, want)
		}
	}
}

func TestHashBlobZipMatchesMembers(t *testing.T) {
	z := zipBytes(t, [][2]string{{"dir/", ""}, {"save.sram", "abc"}, {"clock.rtc", "x"}})
	h, err := HashBlob(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		t.Fatal(err)
	}
	if h.Content != "96cf2f4aa4cff4a47e01cc25e355c5a6" || h.Identity != "900150983cd24fb0d6963f7d28e17f72" {
		t.Fatalf("%+v", h)
	}
}

func TestHashBlobPlain(t *testing.T) {
	h, err := HashBlob(strings.NewReader("abc"), 3)
	if err != nil {
		t.Fatal(err)
	}
	if h.Content != "900150983cd24fb0d6963f7d28e17f72" || h.Identity != "900150983cd24fb0d6963f7d28e17f72" {
		t.Fatalf("%+v", h)
	}
}

func TestHashBlobZipNotAtZero(t *testing.T) {
	z := append([]byte("JUNK"), zipBytes(t, [][2]string{{"save.sram", "abc"}})...)
	h, err := HashBlob(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		t.Fatal(err)
	}
	if want := md5hex(string(z)); h.Content != want || h.Identity != want {
		t.Fatalf("%+v want %s", h, want)
	}
}

func TestHashBlobEmptyZip(t *testing.T) {
	z := zipBytes(t, nil)
	h, err := HashBlob(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		t.Fatal(err)
	}
	if h.Content != "d41d8cd98f00b204e9800998ecf8427e" {
		t.Fatalf("%+v", h)
	}
}

func TestHashBlobTooManyEntries(t *testing.T) {
	entries := make([][2]string, 10001)
	for i := range entries {
		entries[i] = [2]string{fmt.Sprintf("f%05d", i), ""}
	}
	z := zipBytes(t, entries)
	if _, err := HashBlob(bytes.NewReader(z), int64(len(z))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

func TestSame(t *testing.T) {
	a := Hashes{Content: "c1", Identity: "i1"}
	if !a.Same(Hashes{Content: "c2", Identity: "i1"}) || !a.Same(Hashes{Content: "c1", Identity: "i2"}) {
		t.Fatal("expected same")
	}
	if a.Same(Hashes{Content: "c2", Identity: "i2"}) || (Hashes{}).Same(Hashes{}) {
		t.Fatal("expected different")
	}
}
