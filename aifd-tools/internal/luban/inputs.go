package luban

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Options 只接受查表、校验和生成共同支持的参数。
type Options struct {
	Project, Tools, Command, Conf, Target, Format, Out string
	Variants, Expected, Extra                          []string
}

type inputs struct {
	cwd, out, resourceRoot    string
	paths                     []string
	args                      []string
	variants, expected, extra map[string]string
}

func pairs(list []string) (map[string]string, error) {
	out := map[string]string{}
	for _, s := range list {
		key, value, ok := strings.Cut(s, "=")
		if !ok || key == "" || value == "" || strings.ContainsAny(key, " ,;=\t\r\n") || strings.ContainsAny(value, "\r\n") || strings.HasPrefix(key, "-") {
			return nil, fmt.Errorf("expected key=value, got %q", s)
		}
		if _, dup := out[key]; dup {
			return nil, fmt.Errorf("duplicate key %q", key)
		}
		out[key] = value
	}
	return out, nil
}

func (p *inputs) selectors(o Options) error {
	var err error
	if p.variants, err = pairs(o.Variants); err != nil {
		return err
	}
	if p.expected, err = pairs(o.Expected); err != nil {
		return err
	}
	if p.extra, err = pairs(o.Extra); err != nil {
		return err
	}
	for _, m := range []map[string]string{p.variants, p.expected} {
		for k, v := range m {
			if strings.ContainsAny(v, "=,; \t") {
				return fmt.Errorf("use separate key=value arguments for %s", k)
			}
		}
	}
	if p.variants["default"] != "" && len(p.expected) == 0 && o.Command != "schema" {
		return fmt.Errorf("default variant requires --expect-table FullName=variant")
	}
	for name, value := range p.variants {
		if name == "default" {
			continue
		}
		if want, ok := p.expected[name]; ok && want != value {
			return fmt.Errorf("conflicting variant for %s", name)
		}
		p.expected[name] = value
	}
	if o.Conf == "" || o.Target == "" || strings.HasPrefix(o.Target, "-") {
		return fmt.Errorf("--conf and --target required")
	}
	if o.Command == "gen" {
		if o.Format != "go-bin" || o.Out == "" {
			return fmt.Errorf("gen requires --format go-bin and --out <new directory>")
		}
	} else if o.Out != "" || o.Format != "" {
		return fmt.Errorf("--out and --format require gen")
	}
	return nil
}

func inDir(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(rel)
}

func local(root, base, value string) (string, error) {
	if value == "" {
		return "", fmt.Errorf("empty path")
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(base, value)
	}
	value = filepath.Clean(value)
	if err := CheckPath(root, value); err != nil {
		return "", err
	}
	if inDir(filepath.Join(root, ".aifd"), value) {
		return "", fmt.Errorf("reserved project path .aifd")
	}
	return value, nil
}

// 配置相对路径以 conf 所在目录解析，命令行路径以项目根解析。
func (p *inputs) prepare(o Options) error {
	conf, err := local(o.Project, o.Project, o.Conf)
	if err != nil {
		return err
	}
	p.cwd = filepath.Dir(conf)
	b, err := os.ReadFile(conf)
	if err != nil {
		return err
	}
	var cfg struct {
		SchemaFiles []struct{ FileName string }
		Targets     []struct{ Name string }
		DataDir     string
		XArgs       []json.RawMessage
	}
	if err = json.Unmarshal(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}), &cfg); err != nil {
		return fmt.Errorf("luban.conf: %w", err)
	}
	if len(cfg.XArgs) > 0 {
		return fmt.Errorf("luban.conf xargs must be empty; pass supported options with -x")
	}
	found := false
	for _, t := range cfg.Targets {
		if t.Name == o.Target {
			if found {
				return fmt.Errorf("duplicate target %q", o.Target)
			}
			found = true
		}
	}
	if !found {
		return fmt.Errorf("unknown target %q", o.Target)
	}
	p.paths = []string{conf}
	p.args = []string{"--conf", conf, "-t", o.Target}
	for _, v := range o.Variants {
		p.args = append(p.args, "--variant", v)
	}
	paths := []string{cfg.DataDir}
	for _, f := range cfg.SchemaFiles {
		paths = append(paths, f.FileName)
	}
	for _, f := range paths {
		path, err := local(o.Project, p.cwd, f)
		if err != nil {
			return err
		}
		p.paths = append(p.paths, path)
	}
	for _, item := range o.Extra {
		k, v, _ := strings.Cut(item, "=")
		switch k {
		case "pathValidator.rootDir", "l10n.textFile.path":
			prefix := ""
			if k == "l10n.textFile.path" && strings.HasPrefix(v, "*@") {
				prefix = "*@"
				v = v[2:]
			}
			path, err := local(o.Project, o.Project, v)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(o.Project, path)
			if k == "pathValidator.rootDir" {
				p.resourceRoot = path
			}
			p.extra[k] = prefix + filepath.ToSlash(rel)
			p.paths = append(p.paths, path)
			v = prefix + path
		case "l10n.provider":
			if v != "default" {
				return fmt.Errorf("only l10n.provider=default supported")
			}
		case "l10n.textFile.keyFieldName":
		default:
			return fmt.Errorf("unsupported -x %q", k)
		}
		p.args = append(p.args, "-x", k+"="+v)
	}
	if o.Command == "gen" {
		p.out, err = local(o.Project, o.Project, o.Out)
		if err != nil {
			return err
		}
		if _, err = os.Lstat(p.out); !os.IsNotExist(err) {
			return fmt.Errorf("output must not exist: %s", o.Out)
		}
		for _, src := range p.paths {
			if inDir(src, p.out) || inDir(p.out, src) {
				return fmt.Errorf("output overlaps inputs: %s", o.Out)
			}
		}
	}
	return nil
}

func (p *inputs) fingerprint(ctx context.Context, project string) (string, error) {
	files := map[string]string{}
	for _, path := range p.paths {
		if err := CheckPath(project, path); err != nil {
			return "", err
		}
		rel, err := filepath.Rel(project, path)
		if err != nil {
			return "", err
		}
		// 根目录不存在时仍交给路径校验器定位具体字段，目录出现也会改变摘要。
		if path == p.resourceRoot {
			if _, err := os.Lstat(path); os.IsNotExist(err) {
				files[filepath.ToSlash(rel)] = "absent"
				continue
			}
		}
		entries, err := hashFiles(ctx, path)
		if err != nil {
			return "", err
		}
		for k, v := range entries {
			files[filepath.ToSlash(filepath.Join(rel, k))] = v
		}
	}
	return digest(files), nil
}

type table struct {
	Name       string   `json:"fullName"`
	ValueType  string   `json:"valueType"`
	Mode       string   `json:"mode"`
	Index      string   `json:"index"`
	Variant    string   `json:"variant,omitempty"`
	InputFiles []string `json:"inputFiles"`
	Output     string   `json:"outputDataFile"`
}

type schema struct {
	Version int
	Target  string
	Tables  []table
}

// verifyTables 按全名核对编译器最终选中的定义，不能从警告文案推断回退。
func verifyTables(s schema, target string, expected map[string]string) error {
	if s.Version != 2 || s.Target != target || len(s.Tables) == 0 {
		return fmt.Errorf("invalid schema version, target or empty table list")
	}
	seen := map[string]bool{}
	outputs := map[string]bool{}
	for _, t := range s.Tables {
		if t.Name == "" || t.ValueType == "" || seen[t.Name] {
			return fmt.Errorf("incomplete or duplicate table %q", t.Name)
		}
		key := strings.ToLower(t.Output)
		if !filepath.IsLocal(t.Output) || strings.ContainsAny(t.Output, "\\/:") || outputs[key] {
			return fmt.Errorf("invalid or duplicate data file %q", t.Output)
		}
		seen[t.Name] = true
		outputs[key] = true
		if want, ok := expected[t.Name]; ok && t.Variant != want {
			return fmt.Errorf("table %s: expected variant %q, selected %q (%v)", t.Name, want, t.Variant, t.InputFiles)
		}
	}
	for name := range expected {
		if !seen[name] {
			return fmt.Errorf("missing expected table %q", name)
		}
	}
	return nil
}
