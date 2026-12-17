package luban

import (
	"fmt"
	"path/filepath"
	"runtime/debug"
	"strings"
)

func verifyOutputs(tables []table, files map[string]string) error {
	want := map[string]bool{}
	for _, t := range tables {
		want["data/"+t.Output+".bytes"] = true
	}
	code := false
	for path, sum := range files {
		if strings.HasPrefix(path, "cfg/") && strings.HasSuffix(path, ".go") {
			code = true
		} else if want[path] {
			delete(want, path)
		} else {
			return fmt.Errorf("unexpected generated file %q", path)
		}
		if sum == "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
			return fmt.Errorf("empty output %q", path)
		}
	}
	if !code || len(want) > 0 {
		return fmt.Errorf("incomplete candidate: code=%v missing=%v", code, want)
	}
	return nil
}

func (t *task) manifest(before string, files map[string]string) map[string]any {
	id := "(devel)"
	if info, ok := debug.ReadBuildInfo(); ok {
		id = info.Main.Version
		for _, v := range info.Settings {
			if v.Key == "vcs.revision" {
				id += " " + v.Value
			}
			if v.Key == "vcs.modified" && v.Value == "true" {
				id += " dirty"
			}
		}
	}
	conf, _ := filepath.Rel(t.Project, t.args[1])
	assets := map[string]string{}
	for _, a := range Assets(false) {
		assets[a.Name+".7z"] = a.ArchiveSHA
	}
	return map[string]any{
		"version": 1, "cli": id, "luban": Version, "assets": assets, "conf": filepath.ToSlash(conf),
		"inputSha256": before, "target": t.Target, "variants": t.variants, "expected": t.expected,
		"xargs": t.extra, "tables": t.schema.Tables, "format": t.Format, "files": files,
	}
}
