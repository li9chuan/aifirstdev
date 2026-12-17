package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/li9chuan/aifirstdev/aifd-tools/internal/lockfile"
	"github.com/li9chuan/aifirstdev/aifd-tools/internal/luban"
	"github.com/li9chuan/aifirstdev/aifd-tools/internal/toolchain"
)

// TestLubanRelease 按需使用官方三份发布包。普通单测不下载工具。
func TestLubanRelease(t *testing.T) {
	if os.Getenv("AIFD_TEST_LUBAN") != "1" {
		t.Skip("set AIFD_TEST_LUBAN=1 to run the release test")
	}
	root := filepath.Join(t.TempDir(), "project 配表")
	write := func(rel, data string) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(rel string) string {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	call := func(want int, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		got := run(args, &out, &diag, root)
		if got != want {
			t.Fatalf("%v: exit %d, want %d\n%s\n%s", args, got, want, out.String(), diag.String())
		}
		if args[0] == "config" {
			var r luban.Result
			if err := json.Unmarshal(out.Bytes(), &r); err != nil || diag.Len() > 0 || r.ExitCode != want || r.OK != (want == 0) {
				t.Fatalf("invalid result: %s %s %v", out.String(), diag.String(), err)
			}
		}
		return out.String()
	}
	write("aifd.lock", "tools.luban: obsolete\ntools.protoc: 36.2\n")
	call(4, "config", "check", "--json", "--target", "all", "--conf", "luban.conf")
	call(1, "tools", "install", "--dry-run")
	call(0, "tools", "install", "--tool", "luban", "--tool", "luban-mcp")
	call(0, "tools", "install", "--tool", "luban-mcp")
	wantLock := "tools.luban: v5.2.0\ntools.protoc: 36.2\n"
	if read("aifd.lock") != wantLock {
		t.Fatal("wrong tool pins")
	}
	archives := os.Getenv("AIFD_LUBAN_ARCHIVES")
	{
		offline := t.TempDir()
		t.Setenv("AIFD_LUBAN_ARCHIVES", offline)
		call(0, "tools", "install", "--tool", "luban")
		if err := os.WriteFile(filepath.Join(offline, "Luban.7z"), []byte("invalid"), 0600); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(call(1, "tools", "install", "--tool", "luban", "--force"), "sha256 mismatch") {
			t.Fatal("bad digest accepted")
		}
		if read("aifd.lock") != wantLock {
			t.Fatal("lock changed")
		}
		call(0, "tools", "install", "--tool", "luban")
	}
	t.Setenv("AIFD_LUBAN_ARCHIVES", archives)
	dir := toolchain.ProjectToolVersionDir(root, "", "", "luban", luban.Version)
	if err := os.Remove(luban.DLL(dir, luban.Agent)); err != nil {
		t.Fatal(err)
	}
	call(1, "tools", "install", "--tool", "luban")
	call(0, "tools", "install", "--tool", "luban", "--force")
	write("luban.conf", `{"groups":[{"names":["s"],"default":true}],"schemaFiles":[{"fileName":"defs.xml","type":""}],"dataDir":"Data","targets":[{"name":"all","manager":"Tables","groups":["s"],"topModule":"cfg"}],"xargs":[]}`)
	write("defs.xml", `<module name=""><bean name="Item"><var name="id" type="int"/></bean><bean name="Quest"><var name="id" type="int"/><var name="item_id" type="int#ref=TbItem"/></bean><table name="TbItem" value="Item" input="*@item.json"/><table name="TbItem" variant="en" value="Item" input="*@en.json"/><table name="TbQuest" value="Quest" input="*@quest.json"/></module>`)
	write("Data/item.json", `[{"id":1}]`)
	write("Data/en.json", `[{"id":2}]`)
	write("Data/quest.json", `[{"id":1,"item_id":2}]`)
	args := func(command, variant string, tail ...string) []string {
		return append([]string{"config", command, "--json", "--conf", "luban.conf", "--target", "all", "--variant", "default=" + variant, "--expect-table", "TbItem=" + variant}, tail...)
	}
	gen := func(out string) []string { return args("gen", "en", "--format", "go-bin", "--out", out) }
	call(0, args("schema", "en")...)
	call(0, args("check", "en")...)
	call(2, args("check", "typo")...)
	call(0, gen("out/first")...)
	before := read("out/first/manifest.json")
	if !strings.Contains(before, "tbitem.bytes") || !strings.Contains(before, "en.json") || strings.Contains(before, filepath.Base(root)) {
		t.Fatal(before)
	}
	call(2, gen("out/first")...)
	write("Data/quest.json", `[{"id":1,"item_id":999}]`)
	if got := call(1, gen("out/bad")...); !strings.Contains(got, "item_id") || !strings.Contains(got, "quest.json") {
		t.Fatal(got)
	}
	call(4, append(gen("out/cancelled"), "--timeout", "1ns")...)
	guard, err := lockfile.Acquire(root, false)
	if err != nil {
		t.Fatal(err)
	}
	defer guard.Close()
	call(1, "tools", "install", "--tool", "luban", "--force")
	call(4, gen("out/busy")...)
	entries, err := os.ReadDir(filepath.Join(root, "out"))
	if err != nil || len(entries) != 1 || read("out/first/manifest.json") != before {
		t.Fatal("corrupted previous candidate or exposed failed output")
	}
}
