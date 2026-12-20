package dumper_test

import (
	"archive/zip"
	"database/sql"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/services/dumper"
)

func TestFormatSQLLiteral(t *testing.T) {
	cases := []struct {
		name      string
		raw       sql.RawBytes
		isNumeric bool
		isBinary  bool
		want      string
	}{
		{"nil is NULL", nil, false, false, "NULL"},
		{"integer unquoted", sql.RawBytes("42"), true, false, "42"},
		{"decimal unquoted", sql.RawBytes("19.95"), true, false, "19.95"},
		{"binary hex", sql.RawBytes{0xde, 0xad, 0xbe, 0xef}, false, true, "0xdeadbeef"},
		{"empty binary", sql.RawBytes{}, false, true, "''"},
		{"escaped string", sql.RawBytes("it's a \"test\"\nline2\r\\end\x00\x1a"), false, false, `'it\'s a \"test\"\nline2\r\\end\0\Z'`},
		{"unicode string", sql.RawBytes("héllo 世界"), false, false, "'héllo 世界'"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := dumper.FormatSQLLiteral(tc.raw, tc.isNumeric, tc.isBinary)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCreateZipArchiveAndDeleteUnzippedFiles(t *testing.T) {
	dir := t.TempDir()
	tableFile := filepath.Join(dir, "users.sql.gz")
	structFile := filepath.Join(dir, "_database_structure.sql.gz")
	if err := os.WriteFile(tableFile, []byte("dummy-gz-users"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(structFile, []byte("dummy-gz-struct"), 0o640); err != nil {
		t.Fatal(err)
	}

	zipPath, err := dumper.CreateZipArchive([]string{tableFile, structFile}, dir, "testdb")
	if err != nil {
		t.Fatalf("CreateZipArchive failed: %v", err)
	}
	if !strings.HasPrefix(filepath.Base(zipPath), "testdb_") || !strings.HasSuffix(zipPath, ".zip") {
		t.Fatalf("unexpected zip filename: %s", zipPath)
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer zr.Close()

	entries := map[string]string{}
	methods := map[string]uint16{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		entries[f.Name] = string(data)
		methods[f.Name] = f.Method
	}

	for _, want := range []string{"users.sql.gz", "_database_structure.sql.gz", "backup_metadata.json", "extractor.sh"} {
		if _, ok := entries[want]; !ok {
			t.Fatalf("missing zip entry %q (have: %v)", want, entries)
		}
	}
	if methods["users.sql.gz"] != zip.Store {
		t.Fatalf("expected pre-compressed .sql.gz to use zip.Store, got %d", methods["users.sql.gz"])
	}
	if methods["backup_metadata.json"] != zip.Deflate {
		t.Fatalf("expected metadata json to use zip.Deflate, got %d", methods["backup_metadata.json"])
	}

	var meta map[string]any
	if err := json.Unmarshal([]byte(entries["backup_metadata.json"]), &meta); err != nil {
		t.Fatalf("invalid backup_metadata.json: %v", err)
	}
	if meta["database"] != "testdb" {
		t.Fatalf("unexpected metadata database: %v", meta["database"])
	}

	dumper.DeleteUnzippedFiles(dir)
	if _, err := os.Stat(tableFile); !os.IsNotExist(err) {
		t.Fatalf("expected unzipped file to be removed")
	}
	if _, err := os.Stat(zipPath); err != nil {
		t.Fatalf("expected zip file to remain: %v", err)
	}
}
