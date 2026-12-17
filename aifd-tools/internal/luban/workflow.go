package luban

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/li9chuan/aifirstdev/aifd-tools/internal/lockfile"
)

// Result 统一 CLI 和 CI 使用的结果。上游进程退出码单独记录。
type Result struct {
	Version  int      `json:"version"`
	Command  string   `json:"command"`
	OK       bool     `json:"ok"`
	ExitCode int      `json:"exitCode"`
	Stage    string   `json:"stage"`
	Upstream *int     `json:"upstreamExitCode,omitempty"`
	Errors   []string `json:"errors"`
	Result   any      `json:"result"`
}

func Usage(command, message string) Result {
	return Result{Version: 1, Command: command, ExitCode: 3, Stage: "arguments", Errors: []string{message}}
}

type task struct {
	Options
	inputs
	host   string
	reply  Result
	schema schema
}

func (t *task) fail(code int, err error) Result {
	t.reply.ExitCode = code
	t.reply.Errors = append(t.reply.Errors, t.redact(err.Error()))
	return t.reply
}

func (t *task) redact(s string) string {
	s = strings.ReplaceAll(s, t.Project, ".")
	s = strings.ReplaceAll(s, filepath.ToSlash(t.Project), ".")
	if len(s) > 2048 {
		return s[:2048] + "..."
	}
	return s
}

func (t *task) invoke(ctx context.Context, mode, dst string) (json.RawMessage, bool) {
	t.reply.Stage = mode
	var args []string
	if mode == "generate" {
		args = generationArgs(append([]string{DLL(t.Tools, Generator)}, t.args...), dst)
	} else {
		args = append([]string{DLL(t.Tools, Agent), mode}, t.args...)
	}
	p, err := execute(ctx, t.cwd, t.host, args...)
	if err != nil {
		t.fail(4, err)
		return nil, false
	}
	r, logs, err := decode(p, mode)
	if err != nil {
		if strings.Contains(string(p.stderr), "Microsoft.NETCore.App") {
			err = fmt.Errorf("Microsoft.NETCore.App 10 required; check AIFD_DOTNET: %w", err)
		}
		t.reply.Upstream = &p.code
		t.fail(4, err)
		return nil, false
	}
	if p.code == 0 {
		return r.Result, true
	}
	t.reply.Upstream = &p.code
	t.reply.ExitCode = p.code
	if p.code < 1 || p.code > 4 {
		t.reply.ExitCode = 4
	}
	for _, item := range r.Errors {
		var e struct{ Code, Message, File string }
		if json.Unmarshal(item, &e) == nil {
			t.reply.Errors = append(t.reply.Errors, t.redact(strings.TrimSpace(e.Code+" "+e.File+" "+e.Message)))
		}
		if len(t.reply.Errors) >= 12 {
			break
		}
	}
	// 引用失败时 Agent 的 JSON 往往只有 validation_fail。保留日志中的文件与字段。
	for _, line := range strings.Split(string(logs), "\n") {
		if _, detail, ok := strings.Cut(line, "|ERROR|"); ok {
			t.reply.Errors = append(t.reply.Errors, t.redact(strings.TrimSpace(detail)))
		}
		if len(t.reply.Errors) >= 24 {
			break
		}
	}
	if len(t.reply.Errors) == 0 {
		t.reply.Errors = []string{fmt.Sprintf("%s failed with exit %d", mode, p.code)}
	}
	return nil, false
}

func (t *task) success(result any) Result {
	t.reply.OK = true
	t.reply.Result = result
	return t.reply
}

// Run 在同一项目锁和输入快照内完成选表、校验与可选生成。
func Run(ctx context.Context, o Options) Result {
	t := task{Options: o, reply: Result{Version: 1, Command: o.Command, Stage: "arguments", Errors: []string{}}}
	if o.Command != "schema" && o.Command != "check" && o.Command != "gen" {
		return Usage(o.Command, "expected schema, check or gen")
	}
	if err := t.selectors(o); err != nil {
		return t.fail(3, err)
	}
	t.reply.Stage = "tools"
	guard, err := lockfile.Acquire(o.Project, false)
	if err != nil {
		return t.fail(4, err)
	}
	defer guard.Close()
	lock, err := lockfile.Read(o.Project)
	if err != nil {
		return t.fail(4, err)
	}
	if lock.ToolVersion("luban") != Version {
		return t.fail(4, fmt.Errorf("requires tools.luban: %s; run aifd tools install --tool luban", Version))
	}
	if err = CheckPath(o.Project, o.Tools); err != nil {
		return t.fail(4, err)
	}
	if err = Verify(ctx, o.Tools, false); err != nil {
		return t.fail(4, err)
	}
	if t.host, err = Dotnet(); err != nil {
		return t.fail(4, err)
	}
	t.reply.Stage = "inputs"
	if err = t.prepare(o); err != nil {
		return t.fail(2, err)
	}
	before, err := t.fingerprint(ctx, o.Project)
	if err != nil {
		return t.fail(4, err)
	}
	raw, ok := t.invoke(ctx, "schema", "")
	if !ok {
		return t.reply
	}
	if err = json.Unmarshal(raw, &t.schema); err != nil || t.schema.Version != 2 || t.schema.Target != o.Target {
		return t.fail(4, errors.New("invalid Luban schema response or target"))
	}
	t.reply.Stage = "selection"
	if err := verifyTables(t.schema, o.Target, t.expected); err != nil {
		return t.fail(2, err)
	}
	var result any = raw
	if o.Command != "schema" {
		validation, ok := t.invoke(ctx, "validate", "")
		if !ok {
			return t.reply
		}
		var v struct{ Validated bool }
		if json.Unmarshal(validation, &v) != nil || !v.Validated {
			return t.fail(4, errors.New("missing validation confirmation"))
		}
		result = map[string]any{"validated": true, "tables": t.schema.Tables, "inputSha256": before, "target": o.Target}
	}
	if o.Command == "gen" {
		return t.generate(ctx, before)
	}
	if err := t.unchanged(ctx, before); err != nil {
		return t.fail(4, err)
	}
	return t.success(result)
}

func (t *task) unchanged(ctx context.Context, before string) error {
	after, err := t.fingerprint(ctx, t.Project)
	if err != nil {
		return err
	}
	if before != after {
		return errors.New("inputs changed during task; retry on a stable snapshot")
	}
	return ctx.Err()
}

func (t *task) generate(ctx context.Context, before string) Result {
	t.reply.Stage = "candidate"
	parent := filepath.Dir(t.out)
	if err := CheckPath(t.Project, parent); err != nil {
		return t.fail(4, err)
	}
	if err := os.MkdirAll(parent, 0755); err != nil {
		return t.fail(4, err)
	}
	work, err := os.MkdirTemp(parent, ".luban-*")
	if err != nil {
		return t.fail(4, err)
	}
	defer os.RemoveAll(work)
	if _, ok := t.invoke(ctx, "generate", work); !ok {
		return t.reply
	}
	t.reply.Stage = "publish"
	if err = t.unchanged(ctx, before); err != nil {
		return t.fail(4, err)
	}
	files, err := hashFiles(ctx, work)
	if err != nil {
		return t.fail(4, err)
	}
	if err = verifyOutputs(t.schema.Tables, files); err != nil {
		return t.fail(4, err)
	}
	manifest := t.manifest(before, files)
	b, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return t.fail(4, err)
	}
	if err = os.WriteFile(filepath.Join(work, "manifest.json"), append(b, '\n'), 0644); err != nil {
		return t.fail(4, err)
	}
	if err = ctx.Err(); err != nil {
		return t.fail(4, err)
	}
	if err = CheckPath(t.Project, t.out); err != nil {
		return t.fail(4, err)
	}
	if _, err = os.Lstat(t.out); !os.IsNotExist(err) {
		return t.fail(4, errors.New("candidate destination already exists"))
	}
	if err = os.Rename(work, t.out); err != nil {
		return t.fail(4, err)
	}
	rel, _ := filepath.Rel(t.Project, t.out)
	return t.success(map[string]any{"out": filepath.ToSlash(rel), "manifest": manifest})
}
