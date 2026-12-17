package luban

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type capture struct {
	buf      bytes.Buffer
	overflow bool
}

// 即使输出超限也要排空管道，以便子进程退出和回收。
func (c *capture) Write(p []byte) (int, error) {
	const limit = 32 << 20
	n := len(p)
	if n > limit-c.buf.Len() {
		c.overflow = true
		p = p[:limit-c.buf.Len()]
	}
	_, _ = c.buf.Write(p)
	return n, nil
}

type execution struct {
	stdout, stderr []byte
	code           int
}

func execute(ctx context.Context, cwd, exe string, args ...string) (execution, error) {
	var out, diag capture
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = cwd
	cmd.Stdout = &out
	cmd.Stderr = &diag
	cmd.WaitDelay = 2 * time.Second
	closeTree, err := startTree(cmd)
	if err != nil {
		return execution{}, err
	}
	defer closeTree()
	err = cmd.Wait()
	if ctx.Err() != nil {
		return execution{}, ctx.Err()
	}
	if out.overflow || diag.overflow {
		return execution{}, errors.New("tool output exceeds 32 MiB")
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return execution{}, err
	}
	return execution{out.buf.Bytes(), diag.buf.Bytes(), cmd.ProcessState.ExitCode()}, nil
}

type report struct {
	Version  int               `json:"version"`
	OK       *bool             `json:"ok"`
	ExitCode *int              `json:"exitCode"`
	Command  string            `json:"command"`
	Errors   []json.RawMessage `json:"errors"`
	Result   json.RawMessage   `json:"result"`
}

func decode(p execution, command string) (report, []byte, error) {
	payload, log := p.stdout, p.stderr
	if command == "generate" {
		payload, log = p.stderr, p.stdout
	}
	var r report
	if err := json.Unmarshal(payload, &r); err != nil {
		return r, log, fmt.Errorf("invalid %s report (exit %d): %w", command, p.code, err)
	}
	if r.Version != 1 || r.ExitCode == nil || *r.ExitCode != p.code || r.OK == nil || *r.OK != (p.code == 0) ||
		r.Errors == nil || (*r.OK && len(r.Errors) > 0) || (command != "generate" && r.Command != command && !(r.Command == "usage" && p.code == 3)) {
		return r, log, fmt.Errorf("inconsistent %s report (exit %d)", command, p.code)
	}
	return r, log, nil
}

// Probe 只认运行时和 Agent 的结构化能力报告。两个 --version 都会非零退出。
func Probe(ctx context.Context, dir, host string) (string, error) {
	p, err := execute(ctx, dir, host, "--list-runtimes")
	if err != nil {
		return "", err
	}
	var runtime string
	for _, line := range strings.Split(string(p.stdout), "\n") {
		cols := strings.Fields(line)
		if len(cols) >= 2 && cols[0] == "Microsoft.NETCore.App" && strings.HasPrefix(cols[1], "10.") {
			runtime = cols[1]
		}
	}
	if p.code != 0 || runtime == "" {
		return "", fmt.Errorf("Microsoft.NETCore.App 10 missing for %s; set AIFD_DOTNET", host)
	}
	p, err = execute(ctx, dir, host, DLL(dir, Agent), "capabilities")
	if err != nil {
		return "", err
	}
	r, _, err := decode(p, "capabilities")
	if err != nil {
		return "", err
	}
	var caps struct {
		Tool                                  string
		AgentResultVersion, SchemaJsonVersion int
		Modes                                 []string
	}
	if p.code != 0 || json.Unmarshal(r.Result, &caps) != nil || caps.Tool != Agent || caps.AgentResultVersion != 1 || caps.SchemaJsonVersion != 2 {
		return "", errors.New("expected Luban.Agent result v1 and schema v2")
	}
	var schema, validate bool
	for _, mode := range caps.Modes {
		schema = schema || mode == "schema"
		validate = validate || mode == "validate"
	}
	if !schema || !validate {
		return "", errors.New("missing schema or validate capability")
	}
	return runtime, nil
}
