package installer

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/li9chuan/aifirstdev/aifd-tools/internal/luban"
	"github.com/li9chuan/aifirstdev/aifd-tools/internal/toolchain"
)

func TestSingleVersionLuban(t *testing.T) {
	m := DefaultManifest()
	for _, v := range []string{"v1.0.0", "v5.2.1", "any", "*", "5.2.0"} {
		if _, err := m.Plan(toolchain.ToolLuban, v, "windows", "amd64"); err == nil {
			t.Fatalf("accepted %q", v)
		}
	}
	o := Options{ProjectDir: t.TempDir(), Tools: []string{"luban"}, DryRun: true}
	o.Lock.SetToolVersion("luban", "bogus")
	next, results := Install(context.Background(), o)
	if len(results) != 1 || results[0].Version != luban.Version || results[0].Status != StatusDryRun ||
		!strings.Contains(results[0].Message, "Luban.Agent.7z sha256=") || next.ToolVersion("luban") != "bogus" {
		t.Fatalf("%+v %+v", results, next)
	}
	o.Tools = []string{"luban-mcp", "luban"}
	next, results = Install(context.Background(), o)
	if len(results) != 2 || results[0].Tool != "luban" || results[1].Tool != "luban-mcp" ||
		results[1].Status != StatusDryRun || results[1].Version != luban.Version ||
		next.ToolVersion("luban") != "bogus" || o.Lock.ToolVersion("luban") != "bogus" {
		t.Fatalf("unexpected combined plan: %+v, lock=%+v", results, next)
	}
	if _, err := os.Stat(filepath.Join(o.ProjectDir, ".aifd")); !os.IsNotExist(err) {
		t.Fatal("wrote during dry run")
	}
	m.Tools["luban"] = Tool{Type: TypeArchive, Version: luban.Version, Archive: "zip"}
	if _, err := m.Plan("luban", "", "", ""); err == nil {
		t.Fatal("accepted custom replacement")
	}
}

func TestLubanEntries(t *testing.T) {
	good := "Path = Luban/Luban.dll\nSize = 42\n"
	if err := checkLubanEntries(good, "Luban"); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"Path = Luban/../x", "Path = /x", "Path = Luban/C:/x", "Path = Luban/LUBAN.dll", "Path = Luban.Agent/test", "Size = 67108864", "Symbolic Link = a", "Hard Link = b"} {
		if err := checkLubanEntries(good+line, "Luban"); err == nil {
			t.Fatalf("accepted %q", line)
		}
	}
}

func TestLubanPublishWaitsForWindowsHandle(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows directory sharing")
	}
	dir := t.TempDir()
	src, target := filepath.Join(dir, "new"), filepath.Join(dir, "current")
	for _, path := range []string{src, target} {
		if err := os.Mkdir(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Create(filepath.Join(src, "marker"))
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan error, 1)
	time.AfterFunc(100*time.Millisecond, func() { closed <- f.Close() })
	err = publishLuban(src, target)
	if closeErr := <-closed; closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil || !exists(filepath.Join(target, "marker")) || exists(target+".previous") {
		t.Fatalf("reinstall with temporary file handle: %v", err)
	}
}

func TestLubanRecovery(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "bundle")
	if err := os.Mkdir(target+".previous", 0755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(target, "marker")
	if err := os.WriteFile(filepath.Join(target+".previous", "marker"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := recoverLuban(target); err != nil {
		t.Fatal(err)
	}
	if err := publishLuban(filepath.Join(dir, "missing"), target); err == nil {
		t.Fatal("published missing source")
	}
	if b, err := os.ReadFile(marker); err != nil || string(b) != "old" {
		t.Fatal("lost previous directory")
	}
}
