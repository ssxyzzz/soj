package server

// 请求路径并发取数（v0.104.16）契约测试：concurrently 返回时各段都已写完；段内 panic 交回
// 调用方 goroutine 再抛（不让进程退出）；定级三件套改成并发发出后，失败口径与串行时一致
// （配置 / AC 数失败 = 整体不可用，经验调整失败 = 按全 0）。

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/repo"
)

func TestConcurrentlyRunsAllAndWaits(t *testing.T) {
	var done atomic.Int32
	var sum atomic.Int64
	fns := make([]func(), 0, 8)
	for i := int64(1); i <= 8; i++ {
		i := i
		fns = append(fns, func() {
			sum.Add(i)
			done.Add(1)
		})
	}
	concurrently(fns...)
	if got := done.Load(); got != 8 {
		t.Fatalf("返回时应 8 段全部执行完，实际 %d", got)
	}
	if got := sum.Load(); got != 36 {
		t.Fatalf("各段的结果应已写回，实际合计 %d", got)
	}
	concurrently() // 空调用直接返回
}

// 段内 panic 不留在子 goroutine 里（那会让进程退出）：等各段返回后交回调用方 goroutine 再抛，
// 出事时的栈跟着带出来。
func TestConcurrentlyPropagatesPanic(t *testing.T) {
	var done atomic.Int32
	var got any
	func() {
		defer func() { got = recover() }()
		concurrently(
			func() { done.Add(1) },
			func() { panic("boom in segment") },
			func() { done.Add(1) },
		)
	}()
	msg, _ := got.(string)
	if got == nil || !strings.Contains(msg, "boom in segment") || !strings.Contains(msg, "TestConcurrentlyPropagatesPanic") {
		t.Fatalf("应把段内 panic 交回调用方并带出原栈，实际 %q", msg)
	}
	if done.Load() != 2 {
		t.Fatalf("其余两段应照常跑完，实际完成 %d 段", done.Load())
	}
}

// fakeLevelRepo 定级三件套的最小 fake：每个方法按开关返回错误。
type fakeLevelRepo struct {
	cfgErr, countsErr, adjsErr error
}

func (f *fakeLevelRepo) GetLevelConfig(context.Context) (*repo.LevelConfig, error) {
	if f.cfgErr != nil {
		return nil, f.cfgErr
	}
	return &repo.LevelConfig{}, nil
}

func (f *fakeLevelRepo) SolvedDifficultyCounts(context.Context, []int64) (map[int64][10]int64, error) {
	if f.countsErr != nil {
		return nil, f.countsErr
	}
	return map[int64][10]int64{7: {1, 0, 0, 0, 0, 0, 0, 0, 0, 0}}, nil
}

func (f *fakeLevelRepo) SumXpAdjust(context.Context, []int64) (map[int64]int64, error) {
	if f.adjsErr != nil {
		return nil, f.adjsErr
	}
	return map[int64]int64{7: 50}, nil
}

func TestLevelAggFailurePolicy(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name                      string
		f                         *fakeLevelRepo
		ok                        bool
		adjEmpty                  bool
		adjValue                  int64
		countsPresent, cfgPresent bool
	}{
		{"三件全成功", &fakeLevelRepo{}, true, false, 50, true, true},
		{"经验调整失败：降级为全 0、等级照出", &fakeLevelRepo{adjsErr: boom}, true, true, 0, true, true},
		{"配置失败：整体不可用", &fakeLevelRepo{cfgErr: boom}, false, false, 0, false, false},
		{"AC 数失败：整体不可用", &fakeLevelRepo{countsErr: boom}, false, false, 0, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, counts, adjs, ok := levelAgg(context.Background(), tc.f, []int64{7})
			if ok != tc.ok {
				t.Fatalf("ok = %v，期望 %v", ok, tc.ok)
			}
			if (cfg != nil) != tc.cfgPresent || (counts != nil) != tc.countsPresent {
				t.Fatalf("返回值有无不对：cfg 有无 %v（期望 %v）、counts 有无 %v（期望 %v）", cfg != nil, tc.cfgPresent, counts != nil, tc.countsPresent)
			}
			if !tc.ok {
				return
			}
			if tc.adjEmpty {
				if len(adjs) != 0 {
					t.Fatalf("经验调整失败应按全 0（空表），实际 %v", adjs)
				}
				return
			}
			if adjs[7] != tc.adjValue || counts[7][0] != 1 {
				t.Fatalf("各段结果应原样带回：adjs=%v counts=%v", adjs, counts)
			}
		})
	}
}

// slowLevelRepo 三件各花 100ms：串行发出至少 300ms，并发发出约 100ms。
type slowLevelRepo struct{ fakeLevelRepo }

func (s *slowLevelRepo) GetLevelConfig(ctx context.Context) (*repo.LevelConfig, error) {
	time.Sleep(slowLevelStep)
	return s.fakeLevelRepo.GetLevelConfig(ctx)
}

func (s *slowLevelRepo) SolvedDifficultyCounts(ctx context.Context, uids []int64) (map[int64][10]int64, error) {
	time.Sleep(slowLevelStep)
	return s.fakeLevelRepo.SolvedDifficultyCounts(ctx, uids)
}

func (s *slowLevelRepo) SumXpAdjust(ctx context.Context, uids []int64) (map[int64]int64, error) {
	time.Sleep(slowLevelStep)
	return s.fakeLevelRepo.SumXpAdjust(ctx, uids)
}

const slowLevelStep = 100 * time.Millisecond

// 用虚拟时间检查三个独立读取确实重叠，不依赖机器负载。
func TestLevelAggRunsConcurrently(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		if _, _, _, ok := levelAgg(t.Context(), &slowLevelRepo{}, []int64{7}); !ok {
			t.Fatal("应成功")
		}
		if elapsed := time.Since(start); elapsed != slowLevelStep {
			t.Fatalf("expected a single concurrent step, got %s", elapsed)
		}
	})
}

type slowSolutionRepo struct{ *fakeRepo }

func (r slowSolutionRepo) GetUsersByIDs(ctx context.Context, uids []int64) (map[int64]*repo.User, error) {
	time.Sleep(slowLevelStep)
	return r.fakeRepo.GetUsersByIDs(ctx, uids)
}

func (r slowSolutionRepo) GetLevelConfig(ctx context.Context) (*repo.LevelConfig, error) {
	time.Sleep(slowLevelStep)
	return r.fakeRepo.GetLevelConfig(ctx)
}

func (r slowSolutionRepo) LikedDiscussTargets(ctx context.Context, uid int64, kind string, ids []int64) (map[int64]bool, error) {
	time.Sleep(slowLevelStep)
	return r.fakeRepo.LikedDiscussTargets(ctx, uid, kind, ids)
}

func TestSolutionListRunsConcurrently(t *testing.T) {
	e := likeFixture(t)
	h := newTestHandlers(e.f)
	h.repo = slowSolutionRepo{e.f}
	e.f.likes = map[string]map[int64]map[int64]bool{repo.LikeTargetSolution: {1: {2: true}}}
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		if rows := h.solutionListJSON(t.Context(), nil, 2, false); rows == nil || len(rows) != 0 || !time.Now().Equal(start) {
			t.Fatal("empty list must not issue queries")
		}
		rows := h.solutionListJSON(t.Context(), []*repo.Solution{e.f.solutions[3], e.f.solutions[1]}, 2, false)
		if elapsed := time.Since(start); elapsed != slowLevelStep {
			t.Fatalf("authors, levels and likes should overlap, got %s", elapsed)
		}
		if len(rows) != 2 || rows[0]["id"] != int64(3) || rows[0]["liked"] != false ||
			rows[1]["nickname"] != "作者" || rows[1]["level"] == nil || rows[1]["liked"] != true {
			t.Fatalf("incorrect ordering or join: %v", rows)
		}
	})
}

// 端到端：题解列表的某一路取数 panic → 生产同款的 gin.Recovery 兜成 500，进程不退出，
// 下一个请求照常。
func TestSolutionListSegmentPanicBecomes500(t *testing.T) {
	e := likeFixture(t)
	h := newTestHandlers(e.f)
	r := gin.New()
	r.Use(gin.RecoveryWithWriter(io.Discard))
	r.Group("/api", AuthRequired(h)).GET("/problems/:id/solutions", h.ListSolutions)

	e.f.usersPanic = true
	code, out := doJSON(r, "GET", "/api/problems/100/solutions", e.teacher, "")
	if code != http.StatusInternalServerError {
		t.Fatalf("取数段 panic 应由 Recovery 兜成 500，实际 %d %v", code, out)
	}

	// 进程还在、同一套路由照常：关掉 panic 开关后列表照常出
	e.f.usersPanic = false
	code, out = doJSON(r, "GET", "/api/problems/100/solutions", e.teacher, "")
	data, _ := out["data"].(map[string]any)
	if list, _ := data["list"].([]any); code != 200 || len(list) != 2 {
		t.Fatalf("panic 之后的请求应照常 200 且 2 行，实际 %d %v", code, out)
	}
}

// 游标出错时仓库可能同时返回部分作者与错误，不能在同一页混入不完整的作者信息。
type partialAuthorsRepo struct{ *fakeRepo }

func (r partialAuthorsRepo) GetUsersByIDs(context.Context, []int64) (map[int64]*repo.User, error) {
	return map[int64]*repo.User{10: {Nickname: "partial"}}, errors.New("users cursor interrupted")
}

func TestSolutionListPartialAuthors(t *testing.T) {
	e := likeFixture(t)
	h := newTestHandlers(e.f)
	h.repo = partialAuthorsRepo{e.f}
	got := h.solutionListJSON(t.Context(), []*repo.Solution{e.f.solutions[1]}, 2, false)
	if _, ok := got[0]["nickname"]; ok || got[0]["level"] == nil || got[0]["id"] != int64(1) {
		t.Fatalf("failed author read should only omit author details: %v", got)
	}
}

// 结果和错误同时返回时，不能用部分点赞记录覆盖降级值。
type partialLikesRepo struct{ *fakeRepo }

func (r partialLikesRepo) LikedDiscussTargets(context.Context, int64, string, []int64) (map[int64]bool, error) {
	return map[int64]bool{1: true}, errors.New("likes cursor interrupted")
}

func TestSolutionListPartialLikes(t *testing.T) {
	e := likeFixture(t)
	h := newTestHandlers(e.f)
	h.repo = partialLikesRepo{e.f}
	item := e.f.solutions[1]
	item.LikeCount = 3
	row := h.solutionListJSON(t.Context(), []*repo.Solution{item}, 2, false)[0]
	if row["liked"] != false || row["like_count"] != item.LikeCount || row["nickname"] != "作者" || row["level"] == nil {
		t.Fatalf("failed likes read should only omit the highlight: %v", row)
	}
}
