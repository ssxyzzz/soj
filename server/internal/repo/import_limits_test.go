package repo

// 题包导入的时限 / 内存校验与测试数据单文件上限（v0.103 安全加固批；导入用例走真 Mongo，
// 本地不可达自动 skip 同 openTestRepo）：config.yaml 的越界值让本题导入失败并写明原因、
// 不静默改值；data/ 下超过 256MB 的文件在收集阶段即被拒并点名文件。

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"soj/internal/testdata"
)

func TestProblemLimitsProblem(t *testing.T) {
	cases := []struct {
		name   string
		ms, kb int
		bad    string // 期望原因里出现的关键词；空 = 合法
	}{
		{"下界", MinTimeLimitMS, MinMemoryLimitKB, ""},
		{"上界", MaxTimeLimitMS, MaxMemoryLimitKB, ""},
		{"常规题", 1000, 262144, ""},
		{"正式比赛包 3.8GB", 5000, 3999744, ""},
		{"正式比赛包 2GB", 1000, 2097152, ""},
		{"时限偏小", 99, 262144, "时限"},
		{"时限为零", 0, 262144, "时限"},
		{"时限为负", -5, 262144, "时限"},
		{"时限偏大", 600_001, 262144, "时限"},
		{"内存偏小", 1000, 15, "内存"},
		{"内存偏大", 1000, MaxMemoryLimitKB + 1, "内存"},
		{"内存 1TB", 1000, 1 << 30, "内存"},
	}
	for _, tc := range cases {
		got := ProblemLimitsProblem(tc.ms, tc.kb)
		if tc.bad == "" {
			if got != "" {
				t.Errorf("%s：(%d, %d) 应合法，实际 %q", tc.name, tc.ms, tc.kb, got)
			}
			continue
		}
		if !strings.Contains(got, tc.bad) {
			t.Errorf("%s：(%d, %d) 应因%s被拒，实际 %q", tc.name, tc.ms, tc.kb, tc.bad, got)
		}
	}
}

func TestImportDirRejectsOutOfRangeLimits(t *testing.T) {
	im := newAssetImporter(t, false)
	ctx := context.Background()
	bad := map[string]string{
		"time: 1000s\nmemory: 256m\n": "时限", // 1,000,000ms
		"time: 50ms\nmemory: 256m\n":  "时限",
		"time: 1s\nmemory: 8192m\n":   "内存", // 8GB
		"time: 1s\nmemory: 4097m\n":   "内存",
	}
	for cfg, want := range bad {
		dir := t.TempDir()
		writeReplaceDataDir(t, dir, TypeDefault, cfg, nil)
		_, err := im.ImportDir(ctx, dir)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "题包声明") {
			t.Fatalf("config.yaml %q 应因%s越界被拒并写明题包声明值，实际 err=%v", cfg, want, err)
		}
	}
	// 界内照常入库：上界（600s / 4GB）、正式比赛包量级、下界
	ok := []struct {
		cfg string
		ms  int
		kb  int
	}{
		{"time: 600s\nmemory: 4g\n", 600_000, 4 << 20},
		{"time: 5s\nmemory: 3906m\n", 5000, 3999744},
		{"time: 0.1s\nmemory: 16k\n", 100, 16},
	}
	for _, tc := range ok {
		dir := t.TempDir()
		writeReplaceDataDir(t, dir, TypeDefault, tc.cfg, nil)
		p, err := im.ImportDir(ctx, dir)
		if err != nil {
			t.Fatalf("config.yaml %q 应可导入，实际 err=%v", tc.cfg, err)
		}
		if p.TimeLimitMS != tc.ms || p.MemoryLimitKB != tc.kb {
			t.Fatalf("config.yaml %q 入库为 (%dms, %dKB)，期望 (%dms, %dKB)", tc.cfg, p.TimeLimitMS, p.MemoryLimitKB, tc.ms, tc.kb)
		}
	}
}

// 编辑页整包替换数据：config.yaml 越界 → 整包拒收，旧数据与旧时限原样保留；界内 → 照常覆盖。
func TestReplaceDataRejectsOutOfRangeLimits(t *testing.T) {
	im := newAssetImporter(t, false)
	ctx := context.Background()
	dir := t.TempDir()
	writeReplaceDataDir(t, dir, TypeDefault, "time: 1s\nmemory: 256m\n", nil)
	p, err := im.ImportDir(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}

	for cfg, want := range map[string]string{
		"time: 1000s\nmemory: 256m\n": "时限",
		"time: 1s\nmemory: 8192m\n":   "内存",
	} {
		dir2 := t.TempDir()
		writeReplaceDataDir(t, dir2, TypeDefault, cfg, map[string]string{"test1.ans": "9\n"})
		if _, err := im.ReplaceData(ctx, p.ID, dir2); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("config.yaml %q 应因%s越界被拒，实际 err=%v", cfg, want, err)
		}
	}
	got, err := im.Repo.GetProblem(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.TimeLimitMS != 1000 || got.MemoryLimitKB != 262144 {
		t.Errorf("被拒后时限 / 内存应保持原值：得到 (%dms, %dKB)", got.TimeLimitMS, got.MemoryLimitKB)
	}
	if ans := readStored(t, im, p.ID, "data/test1.ans"); ans != "2\n" {
		t.Errorf("被拒后旧数据应原样保留：test1.ans = %q", ans)
	}

	// 不声明时限 / 内存的包照常替换，不受这道闸影响
	dir3 := t.TempDir()
	writeReplaceDataDir(t, dir3, TypeDefault, "", map[string]string{"test1.ans": "4\n"})
	if _, err := im.ReplaceData(ctx, p.ID, dir3); err != nil {
		t.Fatalf("不声明时限 / 内存的替换应通过：%v", err)
	}
	// 界内声明照常覆盖
	dir4 := t.TempDir()
	writeReplaceDataDir(t, dir4, TypeDefault, "time: 100ms\nmemory: 16k\n", nil)
	if _, err := im.ReplaceData(ctx, p.ID, dir4); err != nil {
		t.Fatalf("界内声明应通过：%v", err)
	}
	got, err = im.Repo.GetProblem(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.TimeLimitMS != 100 || got.MemoryLimitKB != 16 {
		t.Errorf("界内声明应覆盖：得到 (%dms, %dKB)，期望 (100ms, 16KB)", got.TimeLimitMS, got.MemoryLimitKB)
	}
}

func TestCollectDataDirRejectsOversizedFile(t *testing.T) {
	sparse := func(t *testing.T, path string, size int64) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := f.Truncate(size); err != nil { // 稀疏文件：只占逻辑大小，不落盘
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	writeReplaceDataDir(t, dir, TypeDefault, "time: 1s\nmemory: 256m\n", nil)
	dataDir := filepath.Join(dir, "data")

	// 超限 1 字节即拒，点名文件
	sparse(t, filepath.Join(dataDir, "test2.in"), testdata.MaxFileBytes+1)
	if err := os.WriteFile(filepath.Join(dataDir, "test2.ans"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, _, err := collectDataDir(dataDir, TypeDefault)
	if err == nil || !strings.Contains(err.Error(), "test2.in") || !strings.Contains(err.Error(), "超过单文件上限") {
		t.Fatalf("超过单文件上限的测试点应被拒并点名文件，实际 err=%v", err)
	}
	// 恰到上限放行
	sparse(t, filepath.Join(dataDir, "test2.in"), testdata.MaxFileBytes)
	pairs, _, _, err := collectDataDir(dataDir, TypeDefault)
	if err != nil || len(pairs) != 2 {
		t.Fatalf("恰好等于上限的测试点应放行，实际 pairs=%d err=%v", len(pairs), err)
	}
	// 附属文件同样受限（会原样落卷）
	sparse(t, filepath.Join(dataDir, "std.cpp"), testdata.MaxFileBytes+1)
	if _, _, _, err := collectDataDir(dataDir, TypeDefault); err == nil || !strings.Contains(err.Error(), "std.cpp") {
		t.Fatalf("超过单文件上限的附属文件应被拒并点名文件，实际 err=%v", err)
	}
}
