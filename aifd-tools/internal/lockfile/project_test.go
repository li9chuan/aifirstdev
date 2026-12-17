package lockfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGuardAndWrite(t *testing.T) {
	d := t.TempDir()
	first, err := Acquire(d, true)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := Acquire(d, false); err == nil {
		second.Close()
		t.Fatal("concurrent guard")
	}
	first.Close()
	second, err := Acquire(d, false)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	var l Lock
	l.SetToolVersion("protoc", "1")
	if err := l.Write(d); err != nil {
		t.Fatal(err)
	}
	l.SetToolVersion("luban", "v5.2.0")
	if err := l.Write(d); err != nil {
		t.Fatal(err)
	}
	got, err := Read(d)
	if err != nil || got.Format() != l.Format() {
		t.Fatalf("%+v %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(d, "aifd.lock"), []byte("bad"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = Read(d); err == nil {
		t.Fatal("accepted broken lock")
	}
}
