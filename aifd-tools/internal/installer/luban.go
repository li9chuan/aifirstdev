package installer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/li9chuan/aifirstdev/aifd-tools/internal/luban"
	"github.com/li9chuan/aifirstdev/aifd-tools/internal/toolchain"
)

func installLuban(ctx context.Context, opts Options, plan Plan, result *Result) error {
	mcp := plan.Name == toolchain.ToolLubanMCP
	assets := luban.Assets(mcp)
	base := strings.TrimRight(plan.URL, "/") + "/"
	cache := os.Getenv("AIFD_LUBAN_ARCHIVES")
	if cache != "" {
		result.URL = cache
	}
	if opts.DryRun {
		result.Status = StatusDryRun
		for _, a := range assets {
			result.Message += fmt.Sprintf("%s.7z sha256=%s ", a.Name, a.ArchiveSHA)
		}
		if prev := opts.Lock.ToolVersion(toolchain.ToolLuban); prev != "" && prev != plan.Version {
			result.Message += "replaces " + prev
		}
		return nil
	}
	target := result.Target
	if err := luban.CheckPath(opts.ProjectDir, target); err != nil {
		return err
	}
	if mcp {
		core := toolchain.ProjectToolVersionDir(opts.ProjectDir, opts.GOOS, opts.GOARCH, toolchain.ToolLuban, luban.Version)
		if opts.Lock.ToolVersion(toolchain.ToolLuban) != luban.Version {
			return fmt.Errorf("install --tool luban first")
		}
		if err := luban.CheckPath(opts.ProjectDir, core); err != nil {
			return err
		}
		if err := luban.Verify(ctx, core, false); err != nil {
			return fmt.Errorf("install --tool luban first: %w", err)
		}
	}
	host, err := luban.Dotnet()
	if err != nil {
		return err
	}
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	if err := luban.CheckPath(opts.ProjectDir, target+".previous"); err != nil {
		return err
	}
	if err := recoverLuban(target); err != nil {
		return err
	}
	if err := luban.CheckPath(opts.ProjectDir, target); err != nil {
		return err
	}
	if exists(target) && !opts.Force {
		if err := luban.Verify(ctx, target, mcp); err != nil {
			return err
		}
		if !mcp {
			if _, err = luban.Probe(ctx, target, host); err != nil {
				return err
			}
		}
		result.Status = StatusSkipped
		result.Message = "verified " + plan.Version
		return nil
	}
	zip, err := sevenZip()
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp(parent, ".install-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	dst := filepath.Join(work, "bundle")
	for _, a := range assets {
		name := a.Name + ".7z"
		var data []byte
		if cache != "" {
			f, err := os.Open(filepath.Join(cache, name))
			if err != nil {
				return err
			}
			data, err = io.ReadAll(io.LimitReader(f, 16<<20))
			f.Close()
			if err != nil {
				return err
			}
		} else {
			data, err = opts.Download(ctx, base+name)
			if err != nil {
				return err
			}
		}
		if err = verifySHA256(data, a.ArchiveSHA); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		archive := filepath.Join(work, name)
		if err = os.WriteFile(archive, data, 0600); err != nil {
			return err
		}
		if err = unpackLuban(ctx, zip, archive, dst, a.Name); err != nil {
			return err
		}
	}
	if err := luban.Verify(ctx, dst, mcp); err != nil {
		return err
	}
	if !mcp {
		if _, err = luban.Probe(ctx, dst, host); err != nil {
			return err
		}
		if err = luban.Smoke(ctx, dst, host, work); err != nil {
			return fmt.Errorf("Luban smoke: %w", err)
		}
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = publishLuban(dst, target); err != nil {
		return err
	}
	result.Status = StatusInstalled
	result.Message = "verified " + plan.Version
	return nil
}

// 只有固定摘要的官方发行包能进入解压步骤，解压前再检查包内布局。
func unpackLuban(ctx context.Context, zip, archive, dst, root string) error {
	listing, err := exec.CommandContext(ctx, zip, "l", "-slt", "-ba", "-sccUTF-8", archive).Output()
	if err != nil {
		return fmt.Errorf("list %s: %w", archive, err)
	}
	if err = checkLubanEntries(string(listing), root); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, zip, "x", "-y", "-o"+dst, archive)
	if log, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("extract %s: %w: %.500s", archive, err, log)
	}
	return nil
}

func checkLubanEntries(list, root string) error {
	seen := map[string]bool{}
	total := int64(0)
	for _, line := range strings.Split(strings.ReplaceAll(list, "\r\n", "\n"), "\n") {
		key, v, _ := strings.Cut(line, " = ")
		switch key {
		case "Path":
			p := strings.ReplaceAll(v, `\`, "/")
			folded := strings.ToLower(p)
			if !filepath.IsLocal(filepath.FromSlash(p)) || filepath.ToSlash(filepath.Clean(p)) != p ||
				strings.Contains(p, ":") || (p != root && !strings.HasPrefix(p, root+"/")) || seen[folded] || len(seen) >= 4096 {
				return fmt.Errorf("invalid archive path %q", p)
			}
			seen[folded] = true
		case "Size":
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 0 || n > (64<<20)-total {
				return fmt.Errorf("invalid Luban archive size")
			}
			total += n
		case "Symbolic Link", "Hard Link", "Alternate Stream":
			return fmt.Errorf("unsupported archive entry %s", key)
		case "Attributes":
			if strings.Contains(v, " lrwx") || strings.Contains(v, "L") {
				return fmt.Errorf("archive link not allowed")
			}
		}
	}
	if total <= 0 || !seen[strings.ToLower(root+"/"+root+".dll")] {
		return fmt.Errorf("missing %s.dll", root)
	}
	return nil
}

func sevenZip() (string, error) {
	paths := []string{"7zz", "7z"}
	if runtime.GOOS == "windows" {
		paths = append(paths, filepath.Join(os.Getenv("ProgramFiles"), "7-Zip", "7z.exe"))
	}
	if s := os.Getenv("AIFD_7Z"); s != "" {
		paths = []string{s}
	}
	for _, p := range paths {
		if path, e := exec.LookPath(p); e == nil {
			return path, nil
		}
	}
	return "", errors.New("7-Zip required for Luban installation; set AIFD_7Z")
}

// Windows 上刚执行过的 DLL 可能仍被短暂占用。持锁切换和回滚时只重试这两种错误。
func renameLubanDir(src, dst string) error {
	const sharingViolation = syscall.Errno(32) // ERROR_SHARING_VIOLATION
	err := os.Rename(src, dst)
	for delay := 20 * time.Millisecond; runtime.GOOS == "windows" && delay <= 640*time.Millisecond; delay *= 2 {
		if !errors.Is(err, os.ErrPermission) && !errors.Is(err, sharingViolation) {
			break
		}
		time.Sleep(delay)
		err = os.Rename(src, dst)
	}
	return err
}

// 仅在持有项目锁时切换。若在两次改名之间退出，重试先恢复先前目录。
func recoverLuban(target string) error {
	backup := target + ".previous"
	if !exists(backup) {
		return nil
	}
	if !exists(target) {
		return renameLubanDir(backup, target)
	}
	return nil
}

func publishLuban(src, target string) error {
	if !exists(target) {
		return renameLubanDir(src, target)
	}
	backup := target + ".previous"
	if exists(backup) {
		return fmt.Errorf("interrupted reinstall: inspect %s before retrying", backup)
	}
	if err := renameLubanDir(target, backup); err != nil {
		return err
	}
	if err := renameLubanDir(src, target); err != nil {
		return errors.Join(err, renameLubanDir(backup, target))
	}
	return os.RemoveAll(backup)
}
