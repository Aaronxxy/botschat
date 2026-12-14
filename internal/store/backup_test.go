package store

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupChecksSnapshotAttachments(t *testing.T) {
	dir, dst := t.TempDir(), t.TempDir()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte("good")))
	if _, err := db.W.Exec(`INSERT INTO files(id,uploader_id,name,mime,size,sha256,created_at)
		VALUES('f1','u1','x','text/plain',4,?,1)`, sum); err != nil {
		t.Fatal(err)
	}
	if err := Backup(dir, dst); err == nil {
		t.Fatal("missing attachment accepted")
	}
	name := filepath.Join("files", sum[:2], sum)
	src := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(src), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Backup(dir, dst); err == nil {
		t.Fatal("corrupt attachment of the right size accepted")
	}
	if err := os.WriteFile(src, []byte("good"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Backup(dir, dst); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dst, name)); err != nil || string(b) != "good" {
		t.Fatalf("attachment = %q: %v", b, err)
	}
}

func TestBackupMissingSource(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "files"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Backup(dir, filepath.Join(dir, "backup")); err == nil {
		t.Fatal("missing database reported as a successful backup")
	}
	if _, err := os.Stat(filepath.Join(dir, "pichat.db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("backup must not create the source database: %v", err)
	}
}

func TestBackupPathsAndRetry(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data #1? 50%")
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := os.Stat(db.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := db.W.Exec("INSERT INTO tool_settings(key,value,updated_at) VALUES('sample','saved',1)"); err != nil {
		t.Fatal(err)
	}
	if err := Backup(dir, filepath.Join(dir, "files", "nested")); err == nil {
		t.Fatal("backup inside attachment tree accepted")
	}
	dst := filepath.Join(dir, "backup")
	if err := os.Mkdir(filepath.Join(dir, SecretFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Backup(dir, dst); err == nil {
		t.Fatal("unreadable secret ignored")
	}
	if err := os.Remove(filepath.Join(dir, SecretFile)); err != nil {
		t.Fatal(err)
	}
	if err := Backup(dir, dst); err != nil {
		t.Fatalf("retry after failed backup: %v", err)
	}
	if err := Backup(dir, dst); err == nil {
		t.Fatal("overwrote a completed backup")
	}
	if st, err := os.Stat(filepath.Join(dst, "files")); err != nil || !st.IsDir() {
		t.Fatalf("missing empty files directory: %v", err)
	}
	copy, err := Open(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer copy.Close()
	var got string
	if err := copy.R.QueryRow("SELECT value FROM tool_settings WHERE key='sample'").Scan(&got); err != nil || got != "saved" {
		t.Fatalf("restored setting = %q, err = %v", got, err)
	}
}
