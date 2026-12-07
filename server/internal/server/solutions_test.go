package server

// 题解点赞契约测试（v0.104.4）：看与赞同一道门槛（未登录 / 题目不可见 / 未满分都进不来，
// 进不来就不落明细）、幂等 toggle、题解须属于该题、通知只发「他人的新点赞」；列表与单条
// 详情的题解行带 like_count / liked 与作者昵称 / 等级 / 头像。

import (
	"context"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"soj/internal/repo"
)

// ---- fakeRepo 补丁（本文件局部；点赞明细的批量查在 handler_httptest_test.go）----

func (f *fakeRepo) GetSolution(_ context.Context, id int64) (*repo.Solution, error) {
	if s, ok := f.solutions[id]; ok {
		return s, nil
	}
	return nil, mongo.ErrNoDocuments
}

func (f *fakeRepo) GetUserSolution(_ context.Context, pid, uid int64) (*repo.Solution, error) {
	for _, s := range f.solutions {
		if s.PID == pid && s.UID == uid {
			return s, nil
		}
	}
	return nil, nil
}

// ListSolutions 真库口径的简化回放：置顶优先，其余按发布时间倒序，再分页。
func (f *fakeRepo) ListSolutions(_ context.Context, pid int64, page, pageSize int) ([]*repo.Solution, int64, error) {
	list := []*repo.Solution{}
	for _, s := range f.solutions {
		if s.PID == pid {
			list = append(list, s)
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Pinned != list[j].Pinned {
			return list[i].Pinned
		}
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})
	total := len(list)
	start, end := (page-1)*pageSize, page*pageSize
	if start > total {
		start = total
	}
	if end > total {
		end = total
	}
	return list[start:end], int64(total), nil
}

// ToggleDiscussLike 与真库同语义：删到明细 = 取消，没删到 = 新赞；计数记在题解种子上。
// 只认题解这一种目标（讨论点赞的 handler 不在本文件覆盖范围）。
func (f *fakeRepo) ToggleDiscussLike(_ context.Context, targetType string, targetID, uid int64) (bool, int64, error) {
	if targetType != repo.LikeTargetSolution {
		return false, 0, mongo.ErrNoDocuments
	}
	if f.likes == nil {
		f.likes = map[string]map[int64]map[int64]bool{}
	}
	if f.likes[targetType] == nil {
		f.likes[targetType] = map[int64]map[int64]bool{}
	}
	if f.likes[targetType][targetID] == nil {
		f.likes[targetType][targetID] = map[int64]bool{}
	}
	who := f.likes[targetType][targetID]
	liked := !who[uid]
	if liked {
		who[uid] = true
	} else {
		delete(who, uid)
	}
	f.solutions[targetID].LikeCount = int64(len(who))
	return liked, f.solutions[targetID].LikeCount, nil
}

// ---- 装配 ----

// solutionsEngine 题解路由（与生产注册同形：挂在 AuthRequired 下）。
func solutionsEngine(h *Handlers) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	authed := r.Group("/api", AuthRequired(h))
	authed.GET("/problems/:id/solutions", h.ListSolutions)
	authed.GET("/problems/:id/solutions/:sid", h.GetSolution)
	authed.POST("/problems/:id/solutions/:sid/like", h.LikeSolution)
	return r
}

type likeEnv struct {
	f                              *fakeRepo
	r                              *gin.Engine
	root, teacher, author, student string
}

// likeFixture 题 100「A+B」上有两篇题解：作者（uid 10）的 sid=1、同学（uid 11）更早发的
// sid=3；题 101 是隐藏题，上面挂着作者的 sid=2。老师群体与 root 过得了题解门槛，学生未满分
// 过不了。作者开了 QQ 头像、同学填了 QQ 但没开——两种头像态各占一个。
func likeFixture(t *testing.T) likeEnv {
	t.Helper()
	f := baseFake()
	f.roles[repo.RoleDefault] = &repo.Role{ID: repo.RoleDefault}
	f.roles[repo.RoleRoot] = &repo.Role{ID: repo.RoleRoot, Perms: []string{repo.PermAll}}
	f.roles["teacher"] = &repo.Role{ID: "teacher", Perms: []string{repo.PermProblemEditAll}}
	f.solutions = map[int64]*repo.Solution{}
	now, earlier := time.Now(), time.Now().Add(-time.Minute)
	f.problems[100] = &repo.Problem{ID: 100, Title: "A+B Problem"}
	f.problems[101] = &repo.Problem{ID: 101, Title: "隐藏题", Hidden: true}
	f.solutions[1] = &repo.Solution{ID: 1, PID: 100, UID: 10, Content: "# 解法", ContentHtml: "<h1>解法</h1>", CreatedAt: now, UpdatedAt: now}
	f.solutions[2] = &repo.Solution{ID: 2, PID: 101, UID: 10, Content: "隐藏题的解", CreatedAt: now, UpdatedAt: now}
	f.solutions[3] = &repo.Solution{ID: 3, PID: 100, UID: 11, Content: "另一篇", ContentHtml: "<p>另一篇</p>", CreatedAt: earlier, UpdatedAt: earlier}

	h := newTestHandlers(f)
	e := likeEnv{f: f, r: solutionsEngine(h)}
	e.root = f.addUser(h, 1, "root", repo.RoleRoot, 0)
	e.teacher = f.addUser(h, 2, "teach", "teacher", 0)
	e.author = f.addUser(h, 10, "author", "teacher", 0)
	f.users[10].Nickname = "作者"
	f.users[10].QQ, f.users[10].QQAvatar = "12345678", true // 开了 QQ 头像 → 行里带 avatar_url
	f.addUser(h, 11, "reader", "teacher", 0)
	f.users[11].Nickname = "同学"
	f.users[11].QQ = "87654321" // 填了 QQ 但没开「QQ头像」→ 不带 avatar_url
	e.student = f.addUser(h, 100, "stu", repo.RoleDefault, 0)
	return e
}

// likeData POST 点赞接口，返回 HTTP 状态码与 data（失败响应 data 为 nil）。
func likeData(t *testing.T, e likeEnv, tok, path string) (int, map[string]any) {
	t.Helper()
	code, out := doJSON(e.r, "POST", path, tok, "")
	data, _ := out["data"].(map[string]any)
	return code, data
}

func TestSolutionLikeGate(t *testing.T) {
	const like = "/api/problems/100/solutions/1/like"

	t.Run("未登录 401", func(t *testing.T) {
		e := likeFixture(t)
		if code, data := likeData(t, e, "", like); code != 401 || data != nil {
			t.Fatalf("未登录应 401，实际 %d %v", code, data)
		}
	})

	t.Run("未满分学生 403 且不落明细", func(t *testing.T) {
		e := likeFixture(t)
		if code, _ := likeData(t, e, e.student, like); code != 403 {
			t.Fatalf("未达门槛应 403，实际 %d", code)
		}
		if len(e.f.likes) != 0 {
			t.Fatalf("被门槛拦下的请求不应留下点赞明细: %v", e.f.likes)
		}
	})

	t.Run("题目不存在 / 隐藏题对学生 404", func(t *testing.T) {
		e := likeFixture(t)
		if code, _ := likeData(t, e, e.teacher, "/api/problems/404/solutions/1/like"); code != 404 {
			t.Fatalf("题目不存在应 404，实际 %d", code)
		}
		// 隐藏题对学生等同不存在：先于题解门槛返回 404，不泄漏「这里有一篇题解」
		if code, _ := likeData(t, e, e.student, "/api/problems/101/solutions/2/like"); code != 404 {
			t.Fatalf("隐藏题应 404，实际 %d", code)
		}
		// 有全量可见权限的老师仍可赞隐藏题上的题解
		if code, data := likeData(t, e, e.root, "/api/problems/101/solutions/2/like"); code != 200 || data["liked"] != true {
			t.Fatalf("root 赞隐藏题的题解应 200 liked=true，实际 %d %v", code, data)
		}
	})

	t.Run("题解不属于该题 / 不存在 404", func(t *testing.T) {
		e := likeFixture(t)
		if code, _ := likeData(t, e, e.teacher, "/api/problems/100/solutions/2/like"); code != 404 {
			t.Fatalf("别题的题解挂在本题下应 404，实际 %d", code)
		}
		if code, _ := likeData(t, e, e.teacher, "/api/problems/100/solutions/999/like"); code != 404 {
			t.Fatalf("题解不存在应 404，实际 %d", code)
		}
		if len(e.f.likes) != 0 {
			t.Fatalf("被拒的请求不应留下点赞明细: %v", e.f.likes)
		}
	})
}

func TestSolutionLikeToggle(t *testing.T) {
	const like = "/api/problems/100/solutions/1/like"

	t.Run("赞 → 取消 → 再赞 幂等 toggle", func(t *testing.T) {
		e := likeFixture(t)
		steps := []struct {
			liked bool
			count float64
		}{{true, 1}, {false, 0}, {true, 1}}
		for i, want := range steps {
			code, data := likeData(t, e, e.teacher, like)
			if code != 200 || data["liked"] != want.liked || data["like_count"] != want.count {
				t.Fatalf("第 %d 次：应 {liked:%v like_count:%v}，实际 %d %v", i+1, want.liked, int(want.count), code, data)
			}
		}
		// 第二人叠加：计数累加，不覆盖
		if code, data := likeData(t, e, e.root, like); code != 200 || data["liked"] != true || data["like_count"] != 2.0 {
			t.Fatalf("第二人点赞应计数 2，实际 %d %v", code, data)
		}
	})

	t.Run("通知只发他人的新点赞", func(t *testing.T) {
		e := likeFixture(t)
		base := e.f.notifications
		likeData(t, e, e.teacher, like) // 他人新赞 → +1
		if got := e.f.notifications - base; got != 1 {
			t.Fatalf("他人新点赞应发 1 条通知，实际 +%d", got)
		}
		likeData(t, e, e.teacher, like) // 取消 → 不发
		if got := e.f.notifications - base; got != 1 {
			t.Fatalf("取消点赞不应发通知，实际累计 +%d", got)
		}
		likeData(t, e, e.author, like) // 作者赞自己 → 不发（自己那篇此时 +1 赞）
		if got := e.f.notifications - base; got != 1 {
			t.Fatalf("自己赞自己不应发通知，实际累计 +%d", got)
		}
		likeData(t, e, e.author, like) // 作者取消自己的赞 → 不发
		if got := e.f.notifications - base; got != 1 {
			t.Fatalf("取消点赞不应发通知，实际累计 +%d", got)
		}
	})

	t.Run("列表与详情带点赞态与作者信息", func(t *testing.T) {
		e := likeFixture(t)
		likeData(t, e, e.teacher, like)

		code, out := doJSON(e.r, "GET", "/api/problems/100/solutions", e.teacher, "")
		data, _ := out["data"].(map[string]any)
		list, _ := data["list"].([]any)
		if code != 200 || len(list) != 2 {
			t.Fatalf("列表应 200 且 2 行（新发的在前），实际 %d %v", code, out)
		}
		row, _ := list[0].(map[string]any)
		if row["id"] != 1.0 || row["liked"] != true || row["like_count"] != 1.0 {
			t.Fatalf("首行应是 sid=1 且 liked=true like_count=1，实际 %v", row)
		}
		if row["nickname"] != "作者" || row["uid"] != 10.0 {
			t.Fatalf("首行作者应为 uid=10 昵称「作者」，实际 %v", row)
		}
		avatar, _ := row["avatar_url"].(string)
		if !strings.Contains(avatar, "qlogo") {
			t.Fatalf("开了 QQ 头像的作者应带 avatar_url，实际 %q", avatar)
		}
		if _, ok := row["level"]; !ok {
			t.Fatalf("等级取数成功应带 level，实际 %v", row)
		}
		if _, has := row["content"]; has {
			t.Fatalf("列表不应带 md 正文（双发让 payload 翻倍），实际 %v", row)
		}
		// 没开「QQ头像」的作者：填了 QQ 也不带 avatar_url，前端回退首字头像
		older, _ := list[1].(map[string]any)
		if older["id"] != 3.0 || older["liked"] != false || older["like_count"] != 0.0 || older["nickname"] != "同学" {
			t.Fatalf("次行应是 sid=3 未赞，实际 %v", older)
		}
		if _, has := older["avatar_url"]; has {
			t.Fatalf("没开 QQ 头像的作者不应带 avatar_url，实际 %v", older)
		}

		// 点赞态随视角：作者本人没赞过
		code, out = doJSON(e.r, "GET", "/api/problems/100/solutions", e.author, "")
		data, _ = out["data"].(map[string]any)
		list, _ = data["list"].([]any)
		row, _ = list[0].(map[string]any)
		if code != 200 || row["liked"] != false || row["like_count"] != 1.0 || data["mine_id"] != 1.0 {
			t.Fatalf("作者视角应 liked=false like_count=1 mine_id=1，实际 %d %v", code, out)
		}

		// 单条详情（编辑取 md 用）：点赞态同构 + 带 md 正文
		code, out = doJSON(e.r, "GET", "/api/problems/100/solutions/1", e.teacher, "")
		data, _ = out["data"].(map[string]any)
		if code != 200 || data["liked"] != true || data["like_count"] != 1.0 || data["content"] != "# 解法" {
			t.Fatalf("单条详情应 liked=true like_count=1 且带正文，实际 %d %v", code, out)
		}

		// 学生看不到列表（门槛）
		if code, _ = doJSON(e.r, "GET", "/api/problems/100/solutions", e.student, ""); code != 403 {
			t.Fatalf("学生读列表应 403，实际 %d", code)
		}
	})
}
