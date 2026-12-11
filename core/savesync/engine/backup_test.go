package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func backupEnv(t *testing.T) (*downloadEnv, *time.Time) {
	t.Helper()
	d := newDownloadEnv(t)
	now := time.Date(2026, 12, 1, 10, 30, 5, 0, time.UTC)
	d.e.Clock = func() time.Time { return now }
	return d, &now
}

func TestBackupNative(t *testing.T) {
	d, _ := backupEnv(t)
	put(t, d.root, "/saves/g.srm", "one")
	put(t, d.root, "/saves/g.rtc", "two")
	l := nativeLocal("/saves", "g.srm")
	members, err := NativeMembers(d.e.Host, "/saves", "g.srm")
	if err != nil {
		t.Fatal(err)
	}
	l.Members = members
	dir, err := d.e.backup(pushGame(), l)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(d.e.BackupDir, "3", "20261201T103005Z")
	if dir != want {
		t.Fatalf("dir = %q, want %q", dir, want)
	}
	for name, content := range map[string]string{"g.srm": "one", "g.rtc": "two"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(b) != content {
			t.Fatalf("%s = %q, %v", name, b, err)
		}
	}
}

func TestBackupNeutral(t *testing.T) {
	d, _ := backupEnv(t)
	dir, err := d.e.backup(pushGame(), neutralLocal())
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "game.sigil"))
	if err != nil || string(b) != "unit-bytes" {
		t.Fatalf("backup = %q, %v", b, err)
	}
}

func TestBackupKeepsNewest(t *testing.T) {
	d, now := backupEnv(t)
	d.e.BackupLimit = 2
	var dirs []string
	for i := 0; i < 3; i++ {
		dir, err := d.e.backup(pushGame(), neutralLocal())
		if err != nil {
			t.Fatal(err)
		}
		d.e.pruneBackups(pushGame())
		dirs = append(dirs, dir)
		*now = now.Add(time.Minute)
	}
	if _, err := os.Stat(dirs[0]); !os.IsNotExist(err) {
		t.Fatal("oldest backup kept")
	}
	for _, dir := range dirs[1:] {
		if _, err := os.Stat(dir); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBackupSameSecond(t *testing.T) {
	d, _ := backupEnv(t)
	first, err := d.e.backup(pushGame(), neutralLocal())
	if err != nil {
		t.Fatal(err)
	}
	second, err := d.e.backup(pushGame(), neutralLocal())
	if err != nil {
		t.Fatal(err)
	}
	third, err := d.e.backup(pushGame(), neutralLocal())
	if err != nil {
		t.Fatal(err)
	}
	if second != first+"-2" || third != first+"-3" {
		t.Fatalf("dirs = %q %q %q", first, second, third)
	}
}

func TestBackupDefaultLimit(t *testing.T) {
	d, now := backupEnv(t)
	d.e.BackupLimit = 0
	for i := 0; i < 7; i++ {
		if _, err := d.e.backup(pushGame(), neutralLocal()); err != nil {
			t.Fatal(err)
		}
		d.e.pruneBackups(pushGame())
		*now = now.Add(time.Minute)
	}
	entries, _ := os.ReadDir(filepath.Join(d.e.BackupDir, "3"))
	if len(entries) != 5 {
		t.Fatalf("kept %d", len(entries))
	}
}

func TestPruneIgnoresForeignFolders(t *testing.T) {
	d, _ := backupEnv(t)
	d.e.BackupLimit = 1
	base := filepath.Join(d.e.BackupDir, "3")
	for _, n := range []string{"20261201T000001Z", "20261201T000002Z", "notes"} {
		if err := os.MkdirAll(filepath.Join(base, n), 0755); err != nil {
			t.Fatal(err)
		}
	}
	d.e.pruneBackups(pushGame())
	for n, want := range map[string]bool{"20261201T000001Z": false, "20261201T000002Z": true, "notes": true} {
		_, err := os.Stat(filepath.Join(base, n))
		if (err == nil) != want {
			t.Errorf("%s exists = %v, want %v", n, err == nil, want)
		}
	}
}

func TestPruneBackupsUnlimited(t *testing.T) {
	d, now := backupEnv(t)
	d.e.BackupLimit = -1
	for i := 0; i < 12; i++ {
		if _, err := d.e.backup(pushGame(), neutralLocal()); err != nil {
			t.Fatal(err)
		}
		d.e.pruneBackups(pushGame())
		*now = now.Add(time.Minute)
	}
	entries, _ := os.ReadDir(filepath.Join(d.e.BackupDir, "3"))
	if len(entries) != 12 {
		t.Fatalf("kept %d", len(entries))
	}
	d.e.BackupLimit = 0
	d.e.pruneBackups(pushGame())
	entries, _ = os.ReadDir(filepath.Join(d.e.BackupDir, "3"))
	if len(entries) != 5 {
		t.Fatalf("kept %d", len(entries))
	}
}
