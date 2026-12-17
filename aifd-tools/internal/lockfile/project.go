package lockfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Read 对缺失的项目锁返回空配置，损坏的锁不能被一次安装清空。
func Read(dir string) (Lock, error) {
	p := filepath.Join(dir, "aifd.lock")
	info, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return Lock{}, nil
	}
	if err != nil {
		return Lock{}, err
	}
	if !info.Mode().IsRegular() {
		return Lock{}, fmt.Errorf("aifd.lock must be a regular file")
	}
	f, err := os.Open(p)
	if err != nil {
		return Lock{}, err
	}
	defer f.Close()
	return Parse(f)
}

// Write 在工具全部就绪后原子替换项目锁。
func (l Lock) Write(dir string) error {
	f, err := os.CreateTemp(dir, ".aifd-lock-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0644); err == nil {
		_, err = f.WriteString(l.Format())
	}
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(dir, "aifd.lock"))
}

// Acquire 由操作系统管理项目互斥，进程中断会自动释放。读者不创建锁文件。
func Acquire(project string, install bool) (*os.File, error) {
	dir := filepath.Join(project, ".aifd")
	if install {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, err
		}
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("missing or invalid .aifd directory; run aifd tools install --tool luban")
	}
	flags := os.O_RDWR
	if install {
		flags |= os.O_CREATE
	}
	path := filepath.Join(dir, "tools.lock")
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("invalid .aifd/tools.lock")
	}
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return nil, fmt.Errorf("open project guard (run aifd tools install --tool luban): %w", err)
	}
	if err := tryLock(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("project tools busy: %w", err)
	}
	return f, nil
}
