package luban

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

const goModule = "github.com/li9chuan/aifirstdev/aifd-config/adapters/luban/bin"

func generationArgs(args []string, dir string) []string {
	return append(args, "-c", "go-bin", "-d", "bin", "-x", "outputCodeDir="+filepath.Join(dir, "cfg"),
		"-x", "outputDataDir="+filepath.Join(dir, "data"), "-x", "lubanGoModule="+goModule, "--strict", "--errorFormat", "json")
}

// Smoke 仅使用内置最小输入，不运行项目中的脚本或配置。
func Smoke(ctx context.Context, dir, host, work string) error {
	root := filepath.Join(work, "probe")
	if err := os.MkdirAll(filepath.Join(root, "Data"), 0755); err != nil {
		return err
	}
	for path, content := range map[string]string{
		"luban.conf":    `{"groups":[{"names":["s"],"default":true}],"schemaFiles":[{"fileName":"schema.xml","type":""}],"dataDir":"Data","targets":[{"name":"all","manager":"Tables","groups":["s"],"topModule":"cfg"}],"xargs":[]}`,
		"schema.xml":    `<module name=""><bean name="Row"><var name="id" type="int"/></bean><table name="TbRow" value="Row" input="*@row.json"/></module>`,
		"Data/row.json": `[{"id":1}]`,
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(content), 0600); err != nil {
			return err
		}
	}
	args := generationArgs([]string{DLL(dir, Generator), "--conf", "luban.conf", "-t", "all"}, root)
	p, err := execute(ctx, root, host, args...)
	if err != nil {
		return err
	}
	if _, _, err := decode(p, "generate"); err != nil {
		return err
	}
	if p.code != 0 {
		return fmt.Errorf("generator exit %d: %.600s", p.code, p.stderr)
	}
	for _, path := range []string{"cfg/Tables.go", "data/tbrow.bytes"} {
		if s, err := os.Stat(filepath.Join(root, path)); err != nil || s.Size() == 0 {
			return fmt.Errorf("missing smoke output %s", path)
		}
	}
	return nil
}
