// Package luban 固定 AIFD 导表工具的发行身份，校验本地安装并执行配置任务。
package luban

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	Version    = "v5.2.0"
	Generator  = "Luban"
	Agent      = "Luban.Agent"
	MCP        = "Luban.Mcp"
	ReleaseURL = "https://github.com/focus-creative-games/luban/releases/download/" + Version + "/"
)

// Asset 同时固定发布包和解压后的目录，离线复用不信任本地自报的版本。
type Asset struct{ Name, ArchiveSHA, TreeSHA string }

func Assets(mcp bool) []Asset {
	if mcp {
		return []Asset{
			{MCP, "2d6aa02f39fd2c17aefb97254f6fa69664485cd03d72d6f4abea7d268943def5", "7513e42c0672554168cf02dce0ab4b4a11be0d239839e6cf8fe2374b7b023758"},
		}
	}
	return []Asset{
		{Generator, "7c03de9736c52bc5603b6e6abedb06c5bfae839bdcbac6710867a343e0096b95", "9d547e770a1ff33a62396b5f2d23c05650a69650f00ce8f21bafffadf358e1d0"},
		{Agent, "238d6a44598a0789ec9b89b6e0fdf5190cdaac8f5a1cf6359e34f1028a76a8e5", "df04f050942ed996aa445801434267ffd28a460e8d00ec3921980598f509a3d7"},
	}
}

func DLL(dir, name string) string { return filepath.Join(dir, name, name+".dll") }

// CheckPath 拒绝项目内的链接和跳出根目录的路径，也检查尚不存在的输出的已有父目录。
func CheckPath(root, path string) error {
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("path outside project: %s", path)
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		root = filepath.Join(root, part)
		info, err := os.Lstat(root)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("linked path: %s", rel)
		}
	}
	return nil
}

func Verify(ctx context.Context, dir string, mcp bool) error {
	assets := Assets(mcp)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != len(assets) {
		return fmt.Errorf("incomplete or unexpected Luban installation in %s", dir)
	}
	for _, a := range assets {
		files, err := hashFiles(ctx, filepath.Join(dir, a.Name))
		if err != nil {
			return err
		}
		if digest(files) != a.TreeSHA {
			return fmt.Errorf("%s %s content mismatch; reinstall with --force", a.Name, Version)
		}
	}
	return nil
}

func hashFiles(ctx context.Context, root string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unsupported file or link: %s", path)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if strings.ContainsAny(rel, "\r\n") {
			return fmt.Errorf("invalid filename %q", rel)
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = fmt.Sprintf("%x", h.Sum(nil))
		return nil
	})
	return files, err
}

// digest 用按相对路径排序的 sha256sum 行计算目录摘要。
func digest(files map[string]string) string {
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		fmt.Fprintf(h, "%s  %s\n", files[k], k)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func Dotnet() (string, error) {
	host := os.Getenv("AIFD_DOTNET")
	if host == "" {
		host = "dotnet"
	}
	path, err := exec.LookPath(host)
	if err != nil {
		return "", fmt.Errorf("Microsoft.NETCore.App 10 required; set AIFD_DOTNET: %w", err)
	}
	return filepath.Abs(path)
}
