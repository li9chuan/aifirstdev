package toolchain

import (
	"context"
	"fmt"
	"time"

	"github.com/li9chuan/aifirstdev/aifd-tools/internal/lockfile"
	"github.com/li9chuan/aifirstdev/aifd-tools/internal/luban"
)

// Luban 仅从项目精确锁定的完整目录解析，忽略通用可执行文件搜索路径。
func (r Resolver) resolveLuban(ctx context.Context, spec Spec, doctor bool) Result {
	mcp := spec.Name == ToolLubanMCP
	version := r.Lock.ToolVersion(ToolLuban)
	result := Result{Name: spec.Name, ExpectedVersion: version, Optional: spec.Optional, Source: "project", Missing: true}
	if version != luban.Version {
		result.Error = fmt.Sprintf("requires tools.luban: %s; run aifd tools install --tool luban", luban.Version)
		return result
	}
	guard, err := lockfile.Acquire(r.ProjectDir, false)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	defer guard.Close()
	dir := ProjectToolVersionDir(r.ProjectDir, r.goos(), r.goarch(), spec.Name, version)
	if err = luban.CheckPath(r.ProjectDir, dir); err == nil {
		err = luban.Verify(ctx, dir, mcp)
	}
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Path = luban.DLL(dir, luban.Generator)
	result.DetectedVersion = version
	if mcp {
		result.Path = luban.DLL(dir, luban.MCP)
	}
	if doctor && !mcp {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		host, err := luban.Dotnet()
		if err != nil {
			result.Error = err.Error()
			return result
		}
		runtime, err := luban.Probe(ctx, dir, host)
		if err != nil {
			result.Error = err.Error()
			return result
		}
		result.DetectedVersion += fmt.Sprintf(" dotnet=%s runtime=%s agent=%s schema=v2 validate", host, runtime, luban.DLL(dir, luban.Agent))
	}
	result.Missing = false
	return result
}
