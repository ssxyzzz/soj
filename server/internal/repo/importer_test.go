package repo

import (
	"context"
	"testing"
)

// 建题表单的隐藏 / 标重复直传位（Importer.Hidden / Duplicate）：传统题与客观题两条落库
// 路径都要带上——隐藏题落库即隐藏，不存在先公开再隐藏的窗口；整包替换数据不动这两个标记
// （编辑页先存状态再替换数据，替换若丢标记，刚存的状态会被冲掉）。真 Mongo，不可达自动 skip。
func TestImporterFormFlagsPersisted(t *testing.T) {
	ctx := context.Background()
	objQuestions := []ObjectiveQuestion{{Kind: ObjJudge, Stem: "对吗", Answer: []int{0}}}
	// 导入后回库核对两个标记
	check := func(t *testing.T, im *Importer, dir string, hidden, duplicate bool) *Problem {
		t.Helper()
		p, err := im.ImportDir(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		got, err := im.Repo.GetProblem(ctx, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Hidden != hidden || got.Duplicate != duplicate {
			t.Fatalf("落库标记 hidden=%v duplicate=%v，期望 %v / %v", got.Hidden, got.Duplicate, hidden, duplicate)
		}
		return got
	}

	cases := []struct {
		name              string
		hidden, duplicate bool
	}{
		{"两项都勾选", true, true},
		{"只勾隐藏", true, false},
		{"只勾标重复", false, true},
		{"都不勾即公开", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			im := newAssetImporter(t, false)
			im.Hidden, im.Duplicate = tc.hidden, tc.duplicate

			dir := t.TempDir()
			writeReplaceDataDir(t, dir, TypeDefault, "time: 1s\nmemory: 256m\n", nil)
			p := check(t, im, dir, tc.hidden, tc.duplicate)

			im.ObjectiveQuestions = objQuestions
			objDir := mkDir(t, map[string]string{
				"problem.md":   "整卷说明",
				"problem.yaml": "title: 客观题\ntype: objective\n",
			})
			check(t, im, objDir, tc.hidden, tc.duplicate)

			// 整包替换数据：两个标记原样保留
			rdir := t.TempDir()
			writeReplaceDataDir(t, rdir, TypeDefault, "time: 2s\nmemory: 512m\n", map[string]string{"test2.in": "3\n", "test2.ans": "4\n"})
			if _, err := im.ReplaceData(ctx, p.ID, rdir); err != nil {
				t.Fatal(err)
			}
			got, err := im.Repo.GetProblem(ctx, p.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Hidden != tc.hidden || got.Duplicate != tc.duplicate {
				t.Fatalf("替换数据后标记被改：hidden=%v duplicate=%v，期望 %v / %v", got.Hidden, got.Duplicate, tc.hidden, tc.duplicate)
			}
		})
	}
}

func TestSeedPID(t *testing.T) {
	cases := []struct {
		name string
		want int64
	}{
		{"1_hello_soj", 1},
		{"5_hidden", 5},
		{"1000 卖皮鞋", 1000},
		{"42_", 42},
		{"12_only_prefix_12", 12},
		{"no_prefix", 0},
		{"abc_def", 0},
		{"0_zero_is_invalid", 0},
		{"-3_negative", 0},
		{"1000abc", 0},
		{"3.5 排序", 0},
		{"2020-肥西真题", 0},
		{"", 0},
	}
	for _, c := range cases {
		if got := seedPID(c.name); got != c.want {
			t.Errorf("seedPID(%q) = %d, want %d", c.name, got, c.want)
		}
	}
}
