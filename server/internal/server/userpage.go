package server

// 用户公开主页（v0.17，plan §2.9）：GET /users/:id/profile，登录可见（未登录由路由
// 守卫弹登录）。本人与他人统一视图，无私有区块；聚合只读，口径与既有公开面一致
//（详见 repo/profile.go 注释）。隐藏题剔除按观察者权限位 problem.view.all 现判——
// 无权限者的计数卡与列表同步缩减，等级经验不受影响（等级聚合不剔隐藏）。

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/repo"
)

// UserProfile 用户公开主页聚合数据。
func (h *Handlers) UserProfile(c *gin.Context) {
	id, okID := parseID(c, "id")
	if !okID {
		return
	}
	ctx := c.Request.Context()
	u, err := h.repo.GetUserByID(ctx, id)
	if repo.IsNotFound(err) {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}

	// 讨论副列仅展示公开排名和解题数，独立加载，不读取提交明细与首 AC 清单。
	if c.Query("view") == "rank" {
		rank, _ := h.rankOf(ctx, id)
		ok(c, gin.H{"rank": rank})
		return
	}

	// 资料区（v0.23 起按本人公开开关下发）：学校/年级/性别/QQ 逐字段判定——
	// 关掉的整字段省略（前端 v-if 渲染）；存量未配置沿用 v0.17 口径（性别/学校/年级公开、QQ 私密）
	vis := u.EffProfileVis()
	out := gin.H{
		"id":         u.ID,
		"username":   u.Username,
		"nickname":   u.Nickname,
		"created_at": u.CreatedAt,
	}
	// 成长计数随同一份用户文档读取，跨日断更规则与排行榜相同。
	out["game"] = gameSummary(u)
	if u.DisplayBadges != nil {
		out["display_badges"] = u.DisplayBadges
	}
	if vis.School {
		out["school"] = u.School
	}
	if vis.Grade {
		out["grade"] = u.GradeName() // 年级显示名（v0.34 结构化）；空串 = 未设置
	}
	if vis.RegionPublic() {
		out["region"] = u.Region
	}
	if vis.Gender {
		out["gender"] = u.Gender
	}
	if vis.QQ {
		out["qq"] = u.QQ
	}
	// QQ 头像（v0.23）：绑定开关开且填了 QQ 号时下发头像直链（QQ 号本身可保持私密）；
	// 前端有 avatar_url 用图，否则回退首字头像
	if u.QQAvatar && u.QQ != "" {
		out["avatar_url"] = qqAvatarURL(u.QQ)
	}

	// 等级（徽章 + 距下一级进度）：聚合失败降级省略，不阻塞主页
	if lv := h.levelBadgeInfo(c, id); lv != nil {
		out["level"] = lv
	}
	// 全站排名（v0.100）：与排行榜同一份快照——默认序（等级 → 经验 → 解题数 → uid）上的
	// 位置，主页名次与榜单等级列名次一致；快照不可用降级省略，不阻塞主页
	if rk, ok := h.rankOf(ctx, id); ok {
		out["rank"] = rk
	} else {
		slog.Warn("用户主页：排行榜快照不可用，省略 rank 字段", "component", "web", "uid", id)
	}

	// 统计卡：提交总数（排除 Cancelled 作废件）/ AC 条数 / AC 率 / 讨论被采纳解答数（v0.24）
	total, accepted, err := h.repo.UserSubmissionStats(ctx, id)
	if err != nil {
		fail(c, http.StatusInternalServerError, "统计失败")
		return
	}
	acRate := 0.0
	if total > 0 {
		acRate = float64(accepted) / float64(total)
	}
	stats := gin.H{"submissions": total, "accepted": accepted, "ac_rate": acRate}
	if answers, err := h.repo.CountUserAcceptedAnswers(ctx, id); err == nil {
		stats["answers_accepted"] = answers
	} else {
		slog.Warn("用户主页：被采纳解答数统计失败，省略字段", "component", "web", "uid", id, "error", err)
	}
	out["stats"] = stats

	if items, err := h.profileRecent(c, id); err == nil {
		out["recent"] = items
	} else {
		slog.Warn("用户主页：近期提交读取失败，省略 recent 字段", "component", "web", "uid", id, "error", err)
	}

	// 首次 AC 清单（全量一次下发，时间窗前端本地切）；隐藏题对无全量可见权限的观察者整条剔除
	if first, err := h.repo.UserFirstAccepted(ctx, id); err == nil {
		seeHidden := hasPerm(c, repo.PermProblemViewAll)
		list := make([]gin.H, 0, len(first))
		for _, e := range first {
			if e.Hidden && !seeHidden {
				continue
			}
			list = append(list, gin.H{
				"pid": e.PID, "title": e.Title, "difficulty": e.Difficulty,
				"hidden": e.Hidden, "first_ac_at": e.FirstACAt,
			})
		}
		out["first_ac"] = list
	} else {
		slog.Warn("用户主页：首次 AC 清单读取失败，省略 first_ac 字段", "component", "web", "uid", id, "error", err)
	}

	// 比赛历史：只含比赛；状态随时段（进行中/成绩未公布/已公布），名次仅在场次
	// 发布后计算——赛时与隐藏期绝不从主页侧漏名次（口径沿用）。
	// 成绩表关闭（scoreboard=false）的场次只显示参与不出名次，尊重组织者设定。
	if contests, err := h.repo.UserContests(ctx, id); err == nil {
		now := time.Now()
		rounds := make([]gin.H, 0, len(contests))
		for _, ct := range contests {
			row := gin.H{
				"id": ct.ID, "title": ct.Title,
				"status": ct.Status(now),
				"start":  ct.Start, "end": ct.End,
			}
			switch {
			case ct.Status(now) != "ended":
				// 进行中（有提交必已开赛，scheduled 仅防御性保留）
			case !ct.Published:
				row["result"] = "hidden" // 已结束、隐藏期未过：成绩未公布
			default:
				row["result"] = "published"
				if ct.Scoreboard {
					if rows, err := h.repo.RoundLeaderboardCached(ctx, repo.KindContest, ct.ID, roundFullScores(ct), roundPIDs(ct)); err == nil {
						row["total_users"] = len(rows)
						for i, r := range rows {
							if r.UID == id {
								row["rank"] = i + 1
								row["score"] = r.Total
								break
							}
						}
					} else {
						slog.Warn("用户主页：场次榜单读取失败，省略名次", "component", "web", "round", ct.ID, "error", err)
					}
				}
			}
			rounds = append(rounds, row)
		}
		out["contests"] = rounds
	} else {
		slog.Warn("用户主页：比赛历史读取失败，省略 contests 字段", "component", "web", "uid", id, "error", err)
	}

	ok(c, out)
}

// 近期提交按提交号倒序展示，同题多次提交保留各自的状态和时间。
// 仅批量补齐当前可见的题目摘要，不读取题面、代码或评测明细。
func (h *Handlers) profileRecent(c *gin.Context, owner int64) ([]gin.H, error) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	recent, err := h.repo.UserRecentSubmissions(ctx, owner, 20)
	if err != nil || len(recent) == 0 {
		return []gin.H{}, err
	}
	pids := make([]int64, 0, len(recent))
	for _, sub := range recent {
		pids = append(pids, sub.ProblemID)
	}
	problems, err := h.repo.ProblemSummariesByIDs(ctx, pids)
	if err != nil {
		return nil, err
	}

	viewer, _, role, _ := currentUser(c)
	privileged := hasPerm(c, repo.PermProblemViewAll)
	var locks map[int64]*contestLock
	if !privileged {
		locks, err = h.loadLockMap(ctx, viewer, role)
		if err != nil {
			return nil, err
		}
	}
	items := make([]gin.H, 0, len(recent))
	for _, sub := range recent {
		p, lock := problems[sub.ProblemID], locks[sub.ProblemID]
		if p == nil || assetViewDenied(p.Hidden || p.Duplicate, privileged, lock) {
			continue
		}
		item := gin.H{
			"id": sub.ID, "pid": sub.ProblemID, "title": p.Title,
			"status": sub.Status, "score": sub.Score, "lang": sub.Language,
			"created_at": sub.CreatedAt,
		}
		if lock == nil || !lock.Round.HideMeta || lock.Round.CreatedBy == viewer {
			item["difficulty"] = p.Difficulty
			item["tags"] = orEmptyInt64(p.Tags)
		}
		items = append(items, item)
	}
	return items, nil
}
