package updater

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestSwapBuildDirHandlesOverlayfsEXDEV(t *testing.T) {
	baseDir := t.TempDir()
	publicDir := filepath.Join(baseDir, "public")
	oldBuild := filepath.Join(publicDir, "build")
	newBuildSrc := filepath.Join(baseDir, "extracted", "public", "build")

	if err := os.MkdirAll(filepath.Join(oldBuild, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldBuild, "manifest.json"), []byte(`{"v":"2.4.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(newBuildSrc, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newBuildSrc, "manifest.json"), []byte(`{"v":"2.5.1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newBuildSrc, "assets", "app.js"), []byte("console.log('2.5.1')"), 0o644); err != nil {
		t.Fatal(err)
	}

	origRename := renamePath
	renamePath = func(oldpath, newpath string) error {
		if oldpath == oldBuild {
			return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: syscall.EXDEV}
		}
		return origRename(oldpath, newpath)
	}
	defer func() { renamePath = origRename }()

	if err := swapBuildDir(publicDir, newBuildSrc); err != nil {
		t.Fatalf("swapBuildDir failed on EXDEV: %v", err)
	}

	gotManifest, err := os.ReadFile(filepath.Join(oldBuild, "manifest.json"))
	if err != nil || string(gotManifest) != `{"v":"2.5.1"}` {
		t.Fatalf("expected updated manifest.json, got %q (err=%v)", string(gotManifest), err)
	}
	if _, err := os.Stat(filepath.Join(publicDir, ".build.new")); !os.IsNotExist(err) {
		t.Fatalf("expected .build.new to be cleaned up")
	}
	if _, err := os.Stat(filepath.Join(publicDir, ".build.old")); !os.IsNotExist(err) {
		t.Fatalf("expected .build.old to be cleaned up")
	}
}
