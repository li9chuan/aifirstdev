package luban

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelectedVariant(t *testing.T) {
	item := table{Name: "TbItem", Output: "item", Variant: "en", ValueType: "ItemEn"}
	shared := table{Name: "TbQuest", Output: "quest", ValueType: "Quest"}
	s := schema{Version: 2, Target: "all", Tables: []table{item, shared}}
	var in inputs
	base := Options{Command: "check", Conf: "luban.conf", Target: "all", Variants: []string{"default=en"}, Expected: []string{"TbItem=en"}}
	if err := in.selectors(base); err != nil {
		t.Fatal(err)
	}
	if err := verifyTables(s, "all", in.expected); err != nil {
		t.Fatal(err)
	}
	for _, variant := range []string{"", "zh"} {
		s.Tables[0].Variant = variant
		if verifyTables(s, "all", in.expected) == nil {
			t.Fatal("accepted fallback", variant)
		}
	}
	s.Tables = []table{item, item}
	if verifyTables(s, "all", in.expected) == nil {
		t.Fatal("duplicate")
	}
	s.Tables = []table{shared}
	if verifyTables(s, "all", in.expected) == nil {
		t.Fatal("missing")
	}
	for _, vs := range [][]string{{"default=en,TbItem=zh"}, {"TbItem=zh"}, {"default=en", "default=en"}, {"=x"}} {
		o := base
		o.Variants = vs
		if in.selectors(o) == nil {
			t.Fatal(vs)
		}
	}
	base.Expected = nil
	if in.selectors(base) == nil {
		t.Fatal("unguarded default")
	}
	base.Variants = []string{"TbItem=en"}
	if in.selectors(base) != nil || in.expected["TbItem"] != "en" {
		t.Fatal("missing explicit assertion")
	}
}

func TestCommandProtocol(t *testing.T) {
	good := []byte(`{"version":1,"ok":true,"exitCode":0,"command":"validate","errors":[],"result":{"validated":true}}`)
	if _, _, err := decode(execution{stdout: good}, "validate"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := decode(execution{stderr: good}, "generate"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []execution{
		{stdout: good, code: 1}, {stderr: good}, {stdout: append(good, '!')},
		{stdout: []byte(`{"version":1,"ok":true,"command":"validate","errors":[]}`)},
		{stdout: []byte(`{"version":1,"ok":true,"exitCode":0,"command":"schema","errors":[]}`)},
		{stdout: []byte(`{"version":1,"ok":true,"exitCode":0,"command":"validate","errors":[{}]}`)},
	} {
		if _, _, err := decode(p, "validate"); err == nil {
			t.Fatalf("accepted %+v", p)
		}
	}
}

func TestPathsAndInputChanges(t *testing.T) {
	root := t.TempDir()
	path := func(rel string) string { return filepath.Join(root, rel) }
	for _, d := range []string{"data", "defs", "prior"} {
		if err := os.Mkdir(path(d), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(f, data string) {
		if err := os.WriteFile(path(f), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	conf := `{"dataDir":"data","schemaFiles":[{"fileName":"defs"}],"targets":[{"name":"all"}],"xargs":[]}`
	write("luban.conf", conf)
	o := Options{Project: root, Command: "gen", Conf: "luban.conf", Target: "all", Out: "build/out", Format: "go-bin"}
	prepare := func(o Options) (*task, error) {
		x := &task{Options: o}
		if err := x.selectors(o); err != nil {
			return x, err
		}
		return x, x.prepare(o)
	}
	for _, out := range []string{"../x", ".aifd/tools/test", "prior", "data/out", "defs/out"} {
		bad := o
		bad.Out = out
		if _, err := prepare(bad); err == nil {
			t.Fatal("unsafe output", out)
		}
	}
	bad := o
	bad.Extra = []string{"outputCodeDir=prior"}
	if _, err := prepare(bad); err == nil {
		t.Fatal("allowed output override")
	}
	write("luban.conf", strings.Replace(conf, "[]", `["unsafe"]`, 1))
	if _, err := prepare(o); err == nil {
		t.Fatal("allowed xargs override")
	}
	write("luban.conf", conf)
	o.Extra = []string{"pathValidator.rootDir=assets"}
	x, err := prepare(o)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	before, err := x.fingerprint(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(path("assets"), 0755); err != nil {
		t.Fatal(err)
	}
	if x.unchanged(ctx, before) == nil {
		t.Fatal("missed appearance of resource root")
	}
	before, err = x.fingerprint(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	write("data/item.json", "[]")
	if x.unchanged(ctx, before) == nil {
		t.Fatal("missed changed data")
	}
	if os.Symlink(path("prior"), path("alias")) == nil {
		o.Out = "alias/out"
		if _, err := prepare(o); err == nil {
			t.Fatal("followed link")
		}
	}
}

func TestCandidateFileSet(t *testing.T) {
	tables := []table{{Output: "tbrow"}}
	files := map[string]string{"cfg/Tables.go": "abc", "data/tbrow.bytes": "def"}
	if err := verifyOutputs(tables, files); err != nil {
		t.Fatal(err)
	}
	files["data/old.bytes"] = "bad"
	if verifyOutputs(tables, files) == nil {
		t.Fatal("stale file")
	}
	delete(files, "data/old.bytes")
	delete(files, "data/tbrow.bytes")
	if verifyOutputs(tables, files) == nil {
		t.Fatal("missing table")
	}
}
