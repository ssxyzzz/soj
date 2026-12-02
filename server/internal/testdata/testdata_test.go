package testdata

// ReadAll 的单文件上限（v0.103 安全加固批）：超过 MaxFileBytes 的文件在读取侧即拒、不读进内存。

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReadAllLimit(t *testing.T) {
	store := NewLocalFS(t.TempDir())
	if err := store.WriteFile(7, "data/a.in", []byte("hello")); err != nil {
		t.Fatal(err)
	}
	got, err := ReadAll(store, 7, "data/a.in")
	if err != nil || string(got) != "hello" {
		t.Fatalf("常规文件读取 = %q, %v", got, err)
	}

	// 超限：稀疏文件（只占逻辑大小），看文件大小即拒
	big := filepath.Join(store.Root, "7", "data", "big.in")
	if err := os.MkdirAll(filepath.Dir(big), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(MaxFileBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err := ReadAll(store, 7, "data/big.in"); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("超限文件应回 ErrFileTooLarge，实际 %v", err)
	}
}
