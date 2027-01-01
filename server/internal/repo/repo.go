// Package repo 是 MongoDB 数据访问层：连接管理、计数器、索引与启动引导。
package repo

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"soj/internal/mdrender"
	"soj/internal/richtext"
	"soj/internal/testdata"
)

// setRenderedHtml 增量更新 set 里含 md 字段时补对应 html 渲染缓存（v0.30 写入时渲染：
// md 永远是唯一事实源，html 是可随时重算的缓存；缺失时前端回退 md 客户端渲染，不坏）。
func setRenderedHtml(set bson.M, mdKey, htmlKey string) {
	if v, ok := set[mdKey].(string); ok {
		set[htmlKey] = mdrender.Render(v)
	}
}

// Repo 聚合所有集合的访问入口。
// v0.32 分层收紧：collection 字段全部私有——外部一律走具名方法（查询契约单点，
// 索引命中有人把关；裸查询下沉见 site_stats.go 等）。
type Repo struct {
	cli            *mongo.Client
	db             *mongo.Database
	users          *mongo.Collection
	roles          *mongo.Collection
	problems       *mongo.Collection
	submissions    *mongo.Collection
	counters       *mongo.Collection
	uploads        *mongo.Collection
	solutions      *mongo.Collection
	tags           *mongo.Collection
	courses        *mongo.Collection
	lessonPacks    *mongo.Collection
	lists          *mongo.Collection // 题单（v0.18.3 章节化自学导航）
	challenges     *mongo.Collection // 挑战模式会话/记录（v0.23）
	discussions    *mongo.Collection // 讨论区主题帖（v0.24，scope+scopeId 通用模型）
	discussReplies *mongo.Collection // 讨论区回复（两层楼中楼）
	discussLikes   *mongo.Collection // 点赞记录（讨论 topic/reply 与题解 solution 共用；目标类型 × id × uid 唯一）
	discussReports *mongo.Collection // 讨论举报队列
	discussMutes   *mongo.Collection // 讨论禁言记录
	notifications  *mongo.Collection // 站内通知（v0.24）
	jadeAwards     *mongo.Collection // 玉首 AC 发放记录（v0.33，{uid,pid} 唯一防重发）
	jadeLedger     *mongo.Collection // 玉流水（v0.33）
	jadeBalances   *mongo.Collection // 玉余额物化（v0.33，条件原子扣减防双花）
	jadeBlessings  *mongo.Collection // 升级祝福审计（v0.40，{uid,level} 唯一幂等）
	achievements   *mongo.Collection // 成就解锁记录（v0.41，{uid,code} 唯一幂等）
	dailyProblems  *mongo.Collection // 每日一题（v0.41，_id = 日期串）
	classroomRaces *mongo.Collection // 课堂 PK（v0.42，班级同题手速赛）

	problemFavorites *mongo.Collection // 题目收藏（v0.86，{uid,pid} 唯一）
	tidyHistory      *mongo.Collection // 整理历史批次（v0.92，apply 留痕全量留存）

	// 系统设置进程缓存（v0.37）：热路径单文档点查 5s 缓存，UpdateSystemSettings
	// 写穿失效。缓存存归一化后的值，外发 clone（调用方拿到独立副本，防误改缓存）。
	setMu    sync.RWMutex
	setCache *SystemSettings
	setAt    time.Time

	// race 榜单微缓存（v0.51）：PK 进行中全班 3s 轮询同一份榜，RaceBoard 聚合
	// 按命中摊薄；短 TTL + raceMs 回写/取消/结算时主动失效兜底正确性。
	// 单副本进程内态（工程备忘口径）。
	raceBoardMu    sync.Mutex
	raceBoardCache map[int64]raceBoardEntry
}

type raceBoardEntry struct {
	rows []RaceRankRow
	// complete = 查询已取尽榜单（返回行数 < 缓存上限）：小榜任意 limit 都可命中
	complete bool
	at       time.Time
}

// Connect 建立 Mongo 连接（容器编排下依赖可能晚就绪，带重试等待）。
// v0.37 显式超时（原全默认：选服 30s/连接 30s，Mongo 重启或抖动时无 deadline 的
// 请求会挂几十秒——「偶发全站转圈」的合理解释）：连不上 5s 快速失败。连接池与
// 操作级超时保持默认——不设全局 op timeout，防误伤长聚合/启动建索引。
func Connect(ctx context.Context, uri, dbName string) (*Repo, error) {
	var cli *mongo.Client
	var err error
	for i := 0; i < 30; i++ {
		cli, err = mongo.Connect(options.Client().
			ApplyURI(uri).
			SetConnectTimeout(5*time.Second).
			SetServerSelectionTimeout(5*time.Second).
			// 池上限显式化（v0.66 批②）：Web/判题分进程后每进程各 60——慢查询堆积
			// 时波及面有界；默认 100 对单机 mongod 偏大且从不显式，属于隐式依赖
			SetMaxPoolSize(60).
			SetMonitor(slowOpMonitor()))
		if err == nil {
			pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			err = cli.Ping(pingCtx, nil)
			cancel()
			if err == nil {
				break
			}
		}
		slog.Warn("等待 MongoDB 就绪", "component", "boot", "error", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	if err != nil {
		return nil, fmt.Errorf("连接 MongoDB 失败: %w", err)
	}
	db := cli.Database(dbName)
	return &Repo{
		cli:            cli,
		db:             db,
		users:          db.Collection("users"),
		roles:          db.Collection("roles"),
		problems:       db.Collection("problems"),
		submissions:    db.Collection("submissions"),
		counters:       db.Collection("counters"),
		uploads:        db.Collection("uploads"),
		solutions:      db.Collection("solutions"),
		tags:           db.Collection("tags"),
		courses:        db.Collection("courses"),
		lessonPacks:    db.Collection("lessonPacks"),
		lists:          db.Collection("lists"),
		challenges:     db.Collection("challenges"),
		discussions:    db.Collection("discussions"),
		discussReplies: db.Collection("discussReplies"),
		discussLikes:   db.Collection("discussLikes"),
		discussReports: db.Collection("discussReports"),
		discussMutes:  db.Collection("discussMutes"),
		notifications: db.Collection("notifications"),
		jadeAwards:    db.Collection("jadeAwards"),
		jadeLedger:    db.Collection("jadeLedger"),
		jadeBalances:  db.Collection("jadeBalances"),
		jadeBlessings: db.Collection("jadeBlessings"),
		achievements:  db.Collection("achievements"),
		dailyProblems: db.Collection("dailyProblems"),
		classroomRaces: db.Collection("classroomRaces"),

		problemFavorites: db.Collection("problemFavorites"),
		tidyHistory:      db.Collection("tidyHistory"),
		raceBoardCache: map[int64]raceBoardEntry{},
	}, nil
}

func (r *Repo) Close(ctx context.Context) error { return r.cli.Disconnect(ctx) }

// ErrEmptyPatch typed 补丁全字段为 nil（调用方应先 Empty() 拦成 400；此哨兵兜底防呆）。
var ErrEmptyPatch = errors.New("没有需要更新的字段")

// Ping 健康检查用。
func (r *Repo) Ping(ctx context.Context) error { return r.cli.Ping(ctx, nil) }

// Bootstrap 创建索引、初始化 admin 账号、把上次异常退出遗留的 Judging 重置为 Pending。
// store 用于需要读测试数据文件的一次性迁移。幂等，每次启动都执行。
func (r *Repo) Bootstrap(ctx context.Context, store testdata.Provider) error {
	if _, err := r.courses.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "published", Value: 1}, {Key: "_id", Value: -1}}}); err != nil {
		return err
	}
	_, err := r.submissions.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "status", Value: 1}, {Key: "_id", Value: 1}}},
		// v0.7.1 队列领取排序：优先级降序 + 先来先服务（批量重测不挤占学生新提交）
		{Keys: bson.D{{Key: "status", Value: 1}, {Key: "priority", Value: -1}, {Key: "_id", Value: 1}}},
		{Keys: bson.D{{Key: "uid", Value: 1}, {Key: "_id", Value: -1}}},
		{Keys: bson.D{{Key: "pid", Value: 1}, {Key: "_id", Value: -1}}},
		{Keys: bson.D{{Key: "contestId", Value: 1}, {Key: "uid", Value: 1}}},
		// v0.25 万题体检：考试侧提交查询（榜单/整场/单人明细）与 contestId 同构，
		// 缺了它 examId 查询全表扫描，考试进行中每次刷提交都扫全库
		{Keys: bson.D{{Key: "examId", Value: 1}, {Key: "_id", Value: -1}}},
		// v0.38 万题库预留：首页统计按时间窗计数/均值（CountSubmissionsSince /
		// AvgJudgeMSRecent 原为 createdAt 全表扫 + 内存排序）
		{Keys: bson.D{{Key: "createdAt", Value: -1}}},
		// v0.38：榜单/做题状态/题单统计类聚合的公共前导过滤（RankBoard/RankMe/
		// UserBestStatuses/ListProblemStats 全部先 status/published 大过滤再分 uid/pid）
		{Keys: bson.D{{Key: "status", Value: 1}, {Key: "published", Value: 1}, {Key: "uid", Value: 1}, {Key: "pid", Value: 1}}},
		// v0.38：效率榜按题取 AC 最快（原内存排序该题全部提交）
		{Keys: bson.D{{Key: "pid", Value: 1}, {Key: "status", Value: 1}, {Key: "timeMs", Value: 1}}},
		// v0.51：RaceBoard 过滤+排序全覆盖（PK 榜全班 3s 轮询 + 每次 race AC 回写 + 结算
		// 三处同源，原 raceId 不在任何索引内全表扫）
		{Keys: bson.D{{Key: "raceId", Value: 1}, {Key: "status", Value: 1}, {Key: "raceMs", Value: 1}, {Key: "_id", Value: 1}}},
		// v0.51：效率榜内存榜（与 timeMs 榜对偶，原该题全部 AC 内存排序）
		{Keys: bson.D{{Key: "pid", Value: 1}, {Key: "status", Value: 1}, {Key: "memKb", Value: 1}, {Key: "timeMs", Value: 1}}},
	})
	if err != nil {
		return err
	}
	// v0.25 万题体检补索引：IsMember 逐班成员查询（原集合扫描，题库列表每请求都跑锁题评估）、
	// 作业列表排序（filter classId + sort sort,_id 降序）、导入同标题查重（skip_same_title 逐题 CountDocuments）
	// v0.51 补 {uid} 反向索引：MyClassIDs/MyClasses（班级列表每请求）、userClassIDs
	// （每次挑战提交创建）、SyncUnameReferences 改名同步——uid 非原复合索引前导，四处全表扫
	if _, err := r.db.Collection("classmembers").Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "classId", Value: 1}, {Key: "uid", Value: 1}}},
		{Keys: bson.D{{Key: "uid", Value: 1}}},
	}); err != nil {
		return err
	}
	// v0.51：班级视图标记（GetClassMarks 班级列表每请求，原零二级索引）
	if _, err := r.db.Collection("classmarks").Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "uid", Value: 1}}},
	}); err != nil {
		return err
	}
	// v0.51：题面图片配额聚合（UploadsUsedBytes 每次上传触发，uploads 原零二级索引）
	if _, err := r.uploads.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "uid", Value: 1}}},
	}); err != nil {
		return err
	}
	// v0.51：开赛提醒扫描（ListRoundsStartingSoon 每分钟 cron 双集合全扫）
	for _, col := range []string{"contests", "exams"} {
		if _, err := r.db.Collection(col).Indexes().CreateMany(ctx, []mongo.IndexModel{
			{Keys: bson.D{{Key: "start", Value: 1}}},
		}); err != nil {
			return err
		}
	}
	if _, err := r.db.Collection("assignments").Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "classId", Value: 1}, {Key: "sort", Value: 1}, {Key: "_id", Value: -1}}},
	}); err != nil {
		return err
	}
	if _, err := r.problems.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "title", Value: 1}}},
		// v0.26 下推链路的筛选索引（后端快赢批补齐）：tags/meta_tags 支撑标签与来源
		// 筛选（multikey）；hidden 支撑 HiddenProblemIDs——每个非特权用户的每次题库
		// 请求与首页 pickFeatured 都查 hidden，此前无索引全表扫
		{Keys: bson.D{{Key: "tags", Value: 1}}},
		{Keys: bson.D{{Key: "meta_tags", Value: 1}}},
		{Keys: bson.D{{Key: "hidden", Value: 1}}},
		// duplicate 支撑非特权题库列表正向下推与状态筛选（v0.47，同 hidden 口径）
		{Keys: bson.D{{Key: "duplicate", Value: 1}}},
	}); err != nil {
		return err
	}
	_, err = r.users.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "uname", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		return err
	}
	// 绑定邮箱/手机（v0.16）：sparse 唯一——多数用户无邮箱（字段缺省）不占号，非空必唯一；
	// v0.51 补 role：UserIDsByRole（下单通知同步路径）与后台用户列表 role 过滤
	if _, err := r.users.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "email", Value: 1}}, Options: options.Index().SetUnique(true).SetSparse(true)},
		{Keys: bson.D{{Key: "phone", Value: 1}}, Options: options.Index().SetUnique(true).SetSparse(true)},
		{Keys: bson.D{{Key: "role", Value: 1}}},
	}); err != nil {
		return err
	}
	// 邮箱验证码（v0.16）：目标+时间取最新有效码；purgeAt TTL 自动清扫（保留 25h 供频控计数）
	if _, err := r.db.Collection("verifyCodes").Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "purpose", Value: 1}, {Key: "target", Value: 1}, {Key: "createdAt", Value: -1}}},
		{Keys: bson.D{{Key: "ip", Value: 1}, {Key: "createdAt", Value: -1}}},
		{Keys: bson.D{{Key: "createdAt", Value: 1}}},
		{Keys: bson.D{{Key: "purgeAt", Value: 1}},
			Options: options.Index().SetExpireAfterSeconds(0)},
	}); err != nil {
		return err
	}
	// 数据包下载记账（v0.8.3；v0.72.1 窗口每日改每周）：按 (uid, day) 记不同题，周窗口查询侧 Distinct pid 计数（同题跨天不重复计数）
	_, err = r.db.Collection("dataDownloads").Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "uid", Value: 1}, {Key: "day", Value: 1}}},
		{Keys: bson.D{{Key: "uid", Value: 1}, {Key: "pid", Value: 1}, {Key: "day", Value: 1}}, Options: options.Index().SetUnique(true)},
	})
	if err != nil {
		return err
	}
	// 经验调整流水（v0.11）：管理端加/减经验按 uid 聚合
	if _, err := r.db.Collection("xpAdjust").Indexes().CreateOne(ctx,
		mongo.IndexModel{Keys: bson.D{{Key: "uid", Value: 1}}}); err != nil {
		return err
	}
	// 挑战模式（v0.23）：会话查询 + 题内榜聚合
	if err := r.ensureChallengeIndexes(ctx); err != nil {
		return err
	}
	// 课堂 PK（v0.42）：班级活动查 + 题维度反查
	if err := r.ensureRaceIndexes(ctx); err != nil {
		return err
	}
	// 讨论区 + 通知中心（v0.24）：三区通用索引 + purgeAt TTL
	if err := r.EnsureDiscussIndexes(ctx); err != nil {
		return err
	}
	// v0.24 验收修复清理：早期 upsert 未显式赋 _id，Mongo 自动生成的 ObjectId 主机
	// 文档会让读取侧 int64 解码失败（角标正常、列表报错）；重启一次性清掉
	if res, err := r.notifications.DeleteMany(ctx, bson.M{"_id": bson.M{"$type": "objectId"}}); err != nil {
		return err
	} else if res.DeletedCount > 0 {
		slog.Info("已清理 ObjectId 主机的通知脏数据（v0.24 验收期产生）", "component", "boot", "count", res.DeletedCount)
	}
	// 安全审计日志（v0.14）：at 上 TTL 索引滚动保留 90 天（mongod 后台清扫，无需应用层定时）；
	// type+at 复合索引供后台按类型筛选
	if _, err := r.db.Collection("securityLogs").Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "at", Value: 1}},
			Options: options.Index().SetExpireAfterSeconds(int32((90 * 24 * time.Hour).Seconds()))},
		{Keys: bson.D{{Key: "type", Value: 1}, {Key: "at", Value: -1}}},
	}); err != nil {
		return err
	}
	// 来源库（v0.12）：名称唯一（表单沉淀/导入登记/root 手工三条路并发不重名）
	if _, err := r.db.Collection("sources").Indexes().CreateOne(ctx,
		mongo.IndexModel{Keys: bson.D{{Key: "name", Value: 1}}, Options: options.Index().SetUnique(true)}); err != nil {
		return err
	}
	// 玉经济体（v0.33）：awards {uid,pid} 唯一防重发 + 流水分页/结算幂等索引
	if err := r.EnsureJadeIndexes(ctx); err != nil {
		return err
	}
	// 实物兑换（v0.33-②）：订单索引
	if err := r.EnsureShopIndexes(ctx); err != nil {
		return err
	}
	// AI 底座（v0.33-③）：调用审计索引（每日上限 + root 翻页）
	if err := r.EnsureAiCallIndexes(ctx); err != nil {
		return err
	}
	// AI 两能（v0.33-④）：提示缓存唯一索引 + 找 bug 结果落档
	if err := r.EnsureAiHintIndexes(ctx); err != nil {
		return err
	}
	// 题解每题每人一篇（2026-10-26）：清历史重复 + 唯一索引兜底并发
	if _, err := r.EnsureSolutionUnique(ctx); err != nil {
		return err
	}
	// 取消置顶归一（v0.104.4 题解 / v0.104.16 讨论话题）：抹除存量 pinned:false，
	// 恢复未置顶组的时间倒序
	if err := r.NormalizePinned(ctx); err != nil {
		return err
	}
	// 题目收藏（v0.86）：{uid,pid} 唯一防重
	if err := r.EnsureProblemFavoriteIndexes(ctx); err != nil {
		return err
	}

	// 初始管理员：users 为空时创建 root / sojroot123（root 角色）；
	// 空用户表同时作为 runMigrations 全新库判定的一环
	usersEmpty := false
	if n, err := r.users.CountDocuments(ctx, bson.M{}); err != nil {
		return err
	} else if n == 0 {
		usersEmpty = true
		uid, err := r.CreateUserWithPassword(ctx, "root", "sojroot123", "超级管理员", RoleRoot)
		if err != nil {
			return err
		}
		_ = uid
		slog.Info("已创建初始管理员: root / sojroot123（请尽快修改密码）", "component", "boot")
	}

	// 角色种子：内置 default/admin/root（不存在才建，不覆盖 root 的调整）
	if err := r.EnsureBuiltinRoles(ctx); err != nil {
		return err
	}

	// 一次性数据迁移（角色体系、班级引用结构等），meta.migrations 记录完成标记；
	// 全新库直接预置历史迁移标记（见 runMigrations），老库升级照旧逐项执行
	if err := r.runMigrations(ctx, store, usersEmpty); err != nil {
		return err
	}

	// 题目计数器对齐现存最大 _id（幂等守卫，每次启动跑：计数器落后会让建题撞 _id）
	if err := r.syncProblemCounter(ctx); err != nil {
		return err
	}

	// 自动题号起点守卫：problem 计数器 $max 到起点-1（默认 1000），首个自动题号 = 1001
	if err := r.SeedProblemCounter(ctx); err != nil {
		return err
	}

	// v0.7.1 队列优先级回填：存量提交补默认高档（幂等，只有升级后首次有改动）
	if res, err := r.submissions.UpdateMany(ctx,
		bson.M{"priority": bson.M{"$exists": false}},
		bson.M{"$set": bson.M{"priority": PriorityHigh}}); err == nil && res.ModifiedCount > 0 {
		slog.Info("已为存量提交补队列优先级默认值", "component", "boot", "count", res.ModifiedCount)
	}

	// 遗留的 Judging（进程被杀时没判完）重新排队
	res, err := r.submissions.UpdateMany(ctx,
		bson.M{"status": "Judging"},
		bson.M{"$set": bson.M{"status": "Pending"},
			"$unset": bson.M{"judge": "", "claimedAt": "", "heartbeatAt": ""}})
	if err == nil && res.ModifiedCount > 0 {
		slog.Info("已把遗留 Judging 提交重新排队", "component", "boot", "count", res.ModifiedCount)
	}

	// 存量 md 渲染缓存迁移（v0.30）：后台渐进补齐，不阻塞启动
	r.bootstrapRenderedHtmlAsync()
	// 年级晋级对齐（v0.34）：启动时跑一次懒触发（跨 9/1 重启也即时晋级；
	// 运行期由读路径兜底），失败不阻塞启动
	if _, perr := r.EnsureGradePromotion(ctx); perr != nil {
		slog.Warn("启动年级晋级检查失败（读路径会重试）", "component", "boot", "error", perr)
	}
	return err
}

// freshSkipFlags 全新库可整体预置的历史迁移标记：全部只服务老库升级——权限位类
// builtinRoles 定义已包含（老库角色文档才靠迁移补发），数据类迁移在空库上空转。
// defaultTagsV1 兼职默认标签树播种、seedV1 归 SeedAll 管理，均不在此列。
var freshSkipFlags = []string{
	"rolesV2", "classRefsV1", "memberRolesV1", "assignmentsV1", "examsV1",
	"samplesMdV1", "solutionManageV1", "submissionViewUserV1", "nicknameEditV1",
	"roundFlagsV1", "classLeaveV1", "assignmentScoreViewV1", "contestScorePermV1",
	"sourceBackfillV1", "adminProblemViewAllV1", "objQuestionsV1",
	"dataDownloadPermV1", "contentMdV1", "difficultyV1", "dataLayoutV2", "listManageV1",
	"gradeNoV1", "discussCreatePermV1", "discussPromotePermV1", "problemImportPermV1", "classEditPermV1",
	"shopRefundKindV1", "blessRenameV1",
}

// runMigrations 按需执行一次性数据迁移，meta.migrations 记录各项完成标记。
// usersEmpty 由 Bootstrap 传入（空用户表 = 本次启动刚做首次初始化）；三空
// （无迁移标记、无用户、无题目）判定为全新部署，一次性预置历史迁移标记后
// 重读标记文档，让下方各块 flagDone 命中自然静默跳过——老库升级路径不受影响。
func (r *Repo) runMigrations(ctx context.Context, store testdata.Provider, usersEmpty bool) error {
	meta := r.db.Collection("meta")
	var done bson.M
	err := meta.FindOne(ctx, bson.M{"_id": "migrations"}).Decode(&done)
	migrationsSeen := err == nil
	if err != nil && !IsNotFound(err) {
		return err
	}
	flagDone := func(k string) bool {
		b, _ := done[k].(bool)
		return b
	}
	setFlag := func(k string) error {
		if _, err := meta.InsertOne(ctx, bson.M{"_id": "migrations"}); err != nil && !mongo.IsDuplicateKeyError(err) {
			return err
		}
		_, err := meta.UpdateOne(ctx, bson.M{"_id": "migrations"}, bson.M{"$set": bson.M{k: true}})
		return err
	}

	if !migrationsSeen && usersEmpty {
		if n, err := r.problems.CountDocuments(ctx, bson.M{}); err != nil {
			return err
		} else if n == 0 {
			for _, k := range freshSkipFlags {
				if err := setFlag(k); err != nil {
					return err
				}
			}
			slog.Info("全新数据库：预置历史迁移标记（老库升级才会逐项执行）", "component", "boot", "count", len(freshSkipFlags))
			if err := meta.FindOne(ctx, bson.M{"_id": "migrations"}).Decode(&done); err != nil {
				return err
			}
		}
	}

	if !flagDone("rolesV2") {
		if err := r.migrateRoles(ctx); err != nil {
			return err
		}
		if err := setFlag("rolesV2"); err != nil {
			return err
		}
		slog.Info("角色体系已迁移到 default/admin/root", "component", "boot")
	}
	if !flagDone("classRefsV1") {
		if err := r.migrateClassRefs(ctx); err != nil {
			return err
		}
		if err := setFlag("classRefsV1"); err != nil {
			return err
		}
		slog.Info("班级题目引用结构已迁移（增加 hidden 标记）", "component", "boot")
	}
	if !flagDone("memberRolesV1") {
		if err := r.migrateMemberRoles(ctx); err != nil {
			return err
		}
		if err := setFlag("memberRolesV1"); err != nil {
			return err
		}
		slog.Info("班级成员角色已迁移（owner/admin/member）", "component", "boot")
	}
	if !flagDone("assignmentsV1") {
		if err := r.migrateAssignments(ctx); err != nil {
			return err
		}
		if err := setFlag("assignmentsV1"); err != nil {
			return err
		}
		slog.Info("班级题目引用已迁移为作业", "component", "boot")
	}
	if !flagDone("examsV1") {
		if err := r.migrateExams(ctx); err != nil {
			return err
		}
		if err := setFlag("examsV1"); err != nil {
			return err
		}
		slog.Info("班级比赛已迁移为考试（exams 集合）", "component", "boot")
	}
	if !flagDone("dataLayoutV2") {
		if err := r.migrateDataLayoutV2(ctx, store); err != nil {
			return err
		}
		if err := setFlag("dataLayoutV2"); err != nil {
			return err
		}
		slog.Info("测试数据卷已换血为 data/<原始文件名> 布局（v0.15 统一题包格式）", "component", "boot")
	}
	if !flagDone("solutionManageV1") {
		// v0.5.2-1：题解管理权限位（初始归属 admin）补发存量 admin 角色
		if _, err := r.roles.UpdateOne(ctx,
			bson.M{"_id": RoleAdmin},
			bson.M{"$addToSet": bson.M{"perms": PermSolutionManage}}); err != nil {
			return err
		}
		if err := setFlag("solutionManageV1"); err != nil {
			return err
		}
		slog.Info("admin 角色已补发题解管理权限位（solution.manage）", "component", "boot")
	}
	if !flagDone("submissionViewUserV1") {
		// v0.5.2-2：查看用户提交明细权限位（初始归属 admin）补发存量 admin 角色
		if _, err := r.roles.UpdateOne(ctx,
			bson.M{"_id": RoleAdmin},
			bson.M{"$addToSet": bson.M{"perms": PermSubmissionViewUser}}); err != nil {
			return err
		}
		if err := setFlag("submissionViewUserV1"); err != nil {
			return err
		}
		slog.Info("admin 角色已补发查看用户提交明细权限位（submission.view.user）", "component", "boot")
	}
	if !flagDone("nicknameEditV1") {
		// v0.6.x：真名下线的同时开放本人昵称修改。旧「查看真实姓名」权限位已从目录删除，
		// 这里顺手清掉角色文档里的残留（EffectivePerms 也会过滤，双保险）。
		if _, err := r.roles.UpdateMany(ctx,
			bson.M{},
			bson.M{"$pull": bson.M{"perms": "user.realname.view"}}); err != nil {
			return err
		}
		if _, err := r.roles.UpdateMany(ctx,
			bson.M{"_id": bson.M{"$in": []string{RoleDefault, RoleAdmin}}},
			bson.M{"$addToSet": bson.M{"perms": PermUserNicknameEdit}}); err != nil {
			return err
		}
		if err := setFlag("nicknameEditV1"); err != nil {
			return err
		}
		slog.Info("已补发昵称修改权限位（user.nickname.edit），真实姓名权限位已清理", "component", "boot")
	}
	if !flagDone("roundFlagsV1") {
		// v0.7：比赛/考试新增「开启成绩表」「赛时隐藏成绩」两个开关。存量场次补默认值：
		// 两者都开——成绩表保持现状可见规则，赛时隐藏成绩保持 OI 现状。
		// 2026-11：新场次创建缺省改为关（UI 反转为「关闭成绩表」开关），存量 true 不动。
		for _, col := range []*mongo.Collection{r.roundsCol(KindContest), r.roundsCol(KindExam)} {
			if _, err := col.UpdateMany(ctx,
				bson.M{"scoreboard": bson.M{"$exists": false}},
				bson.M{"$set": bson.M{"scoreboard": true}}); err != nil {
				return err
			}
			if _, err := col.UpdateMany(ctx,
				bson.M{"hideDuring": bson.M{"$exists": false}},
				bson.M{"$set": bson.M{"hideDuring": true}}); err != nil {
				return err
			}
		}
		if err := setFlag("roundFlagsV1"); err != nil {
			return err
		}
		slog.Info("比赛/考试已补默认开关（成绩表开、赛时隐藏成绩开）", "component", "boot")
	}
	if !flagDone("contestHideMetaV1") {
		// 2026-10-27：比赛新增「赛时隐藏难度与知识点」开关，默认开。存量比赛补 true
		//（考试不同步启用——该开关面向比赛场景，考试保持原行为）。
		if _, err := r.roundsCol(KindContest).UpdateMany(ctx,
			bson.M{"hideMeta": bson.M{"$exists": false}},
			bson.M{"$set": bson.M{"hideMeta": true}}); err != nil {
			return err
		}
		if err := setFlag("contestHideMetaV1"); err != nil {
			return err
		}
		slog.Info("存量比赛已补默认开关（赛时隐藏难度与知识点开）", "component", "boot")
	}
	if !flagDone("classLeaveV1") {
		// v0.7.2：退出班级改为权限位（class.leave）管控，default 刻意不给；
		// admin 角色补发该位（root 走 "*" 恒通，无需补）
		if _, err := r.roles.UpdateOne(ctx,
			bson.M{"_id": RoleAdmin},
			bson.M{"$addToSet": bson.M{"perms": PermClassLeave}}); err != nil {
			return err
		}
		if err := setFlag("classLeaveV1"); err != nil {
			return err
		}
		slog.Info("admin 角色已补发退出班级权限位（class.leave）", "component", "boot")
	}
	if !flagDone("assignmentScoreViewV1") {
		// v0.11：查看班级作业成绩表权限位（assignment.score.view），default 默认开启；
		// 存量 default/admin 角色补发，未持有的成员在作业页只能看到自己的完成进度
		if _, err := r.roles.UpdateMany(ctx,
			bson.M{"_id": bson.M{"$in": []string{RoleDefault, RoleAdmin}}},
			bson.M{"$addToSet": bson.M{"perms": PermAssignmentScoreView}}); err != nil {
			return err
		}
		if err := setFlag("assignmentScoreViewV1"); err != nil {
			return err
		}
		slog.Info("default/admin 角色已补发查看班级作业成绩表权限位（assignment.score.view）", "component", "boot")
	}
	if !flagDone("contestScorePermV1") {
		// v0.11：比赛/考试成绩表两个权限位（查看 / 详情点看），初始归属 admin（root 走 "*" 恒通）；
		// default 刻意不给——普通学生默认看不了比赛成绩表，由老师按角色放开发
		if _, err := r.roles.UpdateOne(ctx,
			bson.M{"_id": RoleAdmin},
			bson.M{"$addToSet": bson.M{"perms": bson.M{"$each": []string{PermContestScoreView, PermContestScoreDetail}}}}); err != nil {
			return err
		}
		if err := setFlag("contestScorePermV1"); err != nil {
			return err
		}
		slog.Info("admin 角色已补发比赛/考试成绩表权限位（contest.score.view / contest.score.detail）", "component", "boot")
	}
	if !flagDone("listManageV1") {
		// v0.18.3：题单管理权限位，初始归属 admin（root 走 "*" 恒通；default 刻意不给）
		if _, err := r.roles.UpdateOne(ctx,
			bson.M{"_id": RoleAdmin},
			bson.M{"$addToSet": bson.M{"perms": PermListManage}}); err != nil {
			return err
		}
		if err := setFlag("listManageV1"); err != nil {
			return err
		}
		slog.Info("admin 角色已补发题单管理权限位（list.manage）", "component", "boot")
	}
	if !flagDone("discussCodeGateRetiredV1") {
		// v0.53 渲染收口：讨论代码门槛功能退役，discussion.code.bypass 权限位从全部
		// 角色清除（含自定义角色存量；字符串级 $pull，无命中天然幂等）。历史补发块
		// discussPermV1 随之移除——已部署环境 flag 已置不再需要；新环境 admin 的
		// manage/rate_exempt 两位由内置角色种子直接带入。
		if _, err := r.roles.UpdateMany(ctx,
			bson.M{"perms": "discussion.code.bypass"},
			bson.M{"$pull": bson.M{"perms": "discussion.code.bypass"}}); err != nil {
			return err
		}
		if err := setFlag("discussCodeGateRetiredV1"); err != nil {
			return err
		}
		slog.Info("讨论代码门槛退役：discussion.code.bypass 权限位已从角色清理", "component", "boot")
	}
	if !flagDone("discussCreatePermV1") {
		// v0.48：发讨论贴权限位（三区主楼 + 回复通用），初始归属 admin（root 走 "*" 恒通；
		// default 刻意不给）
		if _, err := r.roles.UpdateOne(ctx,
			bson.M{"_id": RoleAdmin},
			bson.M{"$addToSet": bson.M{"perms": PermDiscussCreate}}); err != nil {
			return err
		}
		if err := setFlag("discussCreatePermV1"); err != nil {
			return err
		}
		slog.Info("admin 角色已补发发讨论贴权限位（discussion.create）", "component", "boot")
	}
	if !flagDone("discussPromotePermV1") {
		// 仅迁移拆分前实际持有讨论管理权的角色，尊重站点已有的授予与撤回。
		if _, err := r.roles.UpdateMany(ctx, bson.M{"perms": PermDiscussManage},
			bson.M{"$addToSet": bson.M{"perms": PermDiscussPromote}}); err != nil {
			return err
		}
		if err := setFlag("discussPromotePermV1"); err != nil {
			return err
		}
	}
	if !flagDone("problemImportPermV1") {
		// v0.74：批量导入题目权限位自 problem.create 严格拆分（新位 problem.import），
		// 初始归属 admin（root 走 "*" 恒通；default 刻意不给）——存量 admin 补发该位保持
		// 建题+导入双能力不变；存量自定义角色只勾 problem.create 的自此不含导入，由 root
		// 在角色管理按需补勾
		if _, err := r.roles.UpdateOne(ctx,
			bson.M{"_id": RoleAdmin},
			bson.M{"$addToSet": bson.M{"perms": PermProblemImport}}); err != nil {
			return err
		}
		if err := setFlag("problemImportPermV1"); err != nil {
			return err
		}
		slog.Info("admin 角色已补发批量导入题目权限位（problem.import）", "component", "boot")
	}
	if !flagDone("classEditPermV1") {
		// v0.96：班级编辑权限位化（class.edit.own / class.edit.all）。此前建班人/班级管理员
		// 无权限位恒可编辑，位化后 default/admin 补发 edit.own 保持现状（班级管理员可由
		// 任意角色成员担任，两位都补）；edit.all 刻意不给——按需授予教务类自定义角色
		if _, err := r.roles.UpdateMany(ctx,
			bson.M{"_id": bson.M{"$in": []string{RoleDefault, RoleAdmin}}},
			bson.M{"$addToSet": bson.M{"perms": PermClassEditOwn}}); err != nil {
			return err
		}
		if err := setFlag("classEditPermV1"); err != nil {
			return err
		}
		slog.Info("default/admin 角色已补发修改自己的班级权限位（class.edit.own）", "component", "boot")
	}
	if !flagDone("shopRefundKindV1") {
		// v0.101.3：兑换被拒退玉的流水此前误记 bounty_refund（类型显示「悬赏退回」），源头已
		// 改记 shop_refund；存量误记行按说明前缀订正（见 migrateShopRefundKind）
		n, err := r.migrateShopRefundKind(ctx)
		if err != nil {
			return err
		}
		if err := setFlag("shopRefundKindV1"); err != nil {
			return err
		}
		slog.Info("兑换被拒退玉的流水已订正为 shop_refund", "component", "boot", "count", n)
	}
	if !flagDone("blessRenameV1") {
		// v0.101.4：「升维祝福」更名「升级祝福」，源头文案已换；更名前落库的旧词（流水说明 /
		// 升级通知正文 / 倍率来源名）一并订正，流水说明里连乘假象修复前留下的「×2 ×2」顺带
		// 收成「×2」（见 migrateBlessRename）
		n, err := r.migrateBlessRename(ctx)
		if err != nil {
			return err
		}
		if err := setFlag("blessRenameV1"); err != nil {
			return err
		}
		slog.Info("升级祝福更名：存量旧词已订正", "component", "boot", "count", n)
	}
	if !flagDone("sourceBackfillV1") {
		// v0.12：来源四字段存量回填——来源全空的题按标题方括号前缀识别一次
		//（仅回填，识别不出保持空；之后 root 逐题手调）
		cur, err := r.problems.Find(ctx, bson.M{
			"source_type": bson.M{"$in": bson.A{"", nil}},
			"source":      bson.M{"$in": bson.A{"", nil}},
			"year":        bson.M{"$in": bson.A{0, nil}},
			"region":      bson.M{"$in": bson.A{"", nil}},
		})
		if err != nil {
			return err
		}
		var plist []*Problem
		if err := cur.All(ctx, &plist); err != nil {
			return err
		}
		filled := 0
		for _, p := range plist {
			h := ParseSourceHint(p.Title)
			if h.Source == "" && h.Region == "" && h.Year == 0 {
				continue
			}
			set := bson.M{}
			if h.SourceType != "" {
				set["source_type"] = h.SourceType
			}
			if h.Source != "" {
				set["source"] = h.Source
			}
			if h.Year != 0 {
				set["year"] = h.Year
			}
			if h.Region != "" {
				set["region"] = h.Region
			}
			if _, err := r.problems.UpdateOne(ctx, bson.M{"_id": p.ID}, bson.M{"$set": set}); err != nil {
				return err
			}
			filled++
		}
		if err := setFlag("sourceBackfillV1"); err != nil {
			return err
		}
		slog.Info("来源四字段存量回填完成", "component", "boot", "filled", filled, "scanned", len(plist))
	}
	if !flagDone("adminProblemViewAllV1") {
		// v0.7.2：存量 admin 角色补发「题库全量可见」——builtin 定义一直包含该位，
		// 但早期创建的角色文档没有它且从未补发过（导致存量 admin 看不到隐藏题/锁定标记）
		if _, err := r.roles.UpdateOne(ctx,
			bson.M{"_id": RoleAdmin},
			bson.M{"$addToSet": bson.M{"perms": PermProblemViewAll}}); err != nil {
			return err
		}
		if err := setFlag("adminProblemViewAllV1"); err != nil {
			return err
		}
		slog.Info("admin 角色已补发题库全量可见权限位（problem.view.all）", "component", "boot")
	}
	if !flagDone("objQuestionsV1") {
		// v0.9.3：客观题从单题（question）升级为多小题（questions[]）。
		// 存量：把 question 文档搬进 questions[1]（分值 100）；提交侧 answer/blanks
		// 搬进 objAnswers[0]，旧字段 $unset。
		cur, err := r.problems.Find(ctx, bson.M{"question": bson.M{"$exists": true}})
		if err != nil {
			return err
		}
		var plist []*Problem
		if err := cur.All(ctx, &plist); err != nil {
			return err
		}
		for _, p := range plist {
			var raw struct {
				Question *ObjectiveQuestion `bson:"question"`
			}
			if err := r.problems.FindOne(ctx, bson.M{"_id": p.ID}).Decode(&raw); err != nil || raw.Question == nil {
				continue
			}
			q := *raw.Question
			if q.Score <= 0 {
				q.Score = 100
			}
			if _, err := r.problems.UpdateOne(ctx, bson.M{"_id": p.ID}, bson.M{
				"$set":   bson.M{"questions": []ObjectiveQuestion{q}},
				"$unset": bson.M{"question": ""},
			}); err != nil {
				return err
			}
		}
		// 提交：answer/blanks → objAnswers[0]
		scur, err := r.submissions.Find(ctx, bson.M{"$or": []bson.M{
			{"answer": bson.M{"$exists": true}}, {"blanks": bson.M{"$exists": true}},
		}})
		if err != nil {
			return err
		}
		var slist []*Submission
		if err := scur.All(ctx, &slist); err != nil {
			return err
		}
		for _, sub := range slist {
			oa := ObjectiveAnswer{}
			if len(sub.Answer) > 0 {
				oa.Answer = sub.Answer
			}
			if len(sub.Blanks) > 0 {
				oa.Blanks = sub.Blanks
			}
			if _, err := r.submissions.UpdateOne(ctx, bson.M{"_id": sub.ID}, bson.M{
				"$set":   bson.M{"objAnswers": []ObjectiveAnswer{oa}},
				"$unset": bson.M{"answer": "", "blanks": ""},
			}); err != nil {
				return err
			}
		}
		if err := setFlag("objQuestionsV1"); err != nil {
			return err
		}
		slog.Info("客观题已升级多小题", "component", "boot", "problems", len(plist), "submissions", len(slist))
	}
	if !flagDone("dataDownloadPermV1") {
		// v0.8.3：下载数据权限位（初始归属 admin）补发存量 admin 角色
		if _, err := r.roles.UpdateOne(ctx,
			bson.M{"_id": RoleAdmin},
			bson.M{"$addToSet": bson.M{"perms": PermProblemDataDownload}}); err != nil {
			return err
		}
		if err := setFlag("dataDownloadPermV1"); err != nil {
			return err
		}
		slog.Info("admin 角色已补发下载数据权限位（problem.data.download）", "component", "boot")
	}
	if !flagDone("contentMdV1") {
		if err := r.migrateContentMd(ctx); err != nil {
			return err
		}
		if err := setFlag("contentMdV1"); err != nil {
			return err
		}
		slog.Info("HTML 富文本字段已回迁为 markdown（v0.8 编辑器换回 Vditor）", "component", "boot")
	}
	if !flagDone("difficultyV1") {
		// v0.11：存量题按通过率启发式预估难度（显式设过的题不动；D10 仅手工给）
		if err := r.migrateDifficultyEstimate(ctx); err != nil {
			return err
		}
		if err := setFlag("difficultyV1"); err != nil {
			return err
		}
	}
	if !flagDone("gradeNoV1") {
		// v0.34：年级自由文本 → gradeNo 档位（转不出的置未设置由 root 补录），
		// 晋级标记垫到当前学年（迁移不算晋级）
		if _, _, err := r.migrateGradeNo(ctx); err != nil {
			return err
		}
		if err := setFlag("gradeNoV1"); err != nil {
			return err
		}
	}
	if !flagDone("defaultTagsV1") {
		// v0.11：全新部署（树不存在或为空）注入默认标签树；已有树的部署永不触碰
		inserted, err := r.EnsureDefaultTagTree(ctx)
		if err != nil {
			return err
		}
		if err := setFlag("defaultTagsV1"); err != nil {
			return err
		}
		if inserted {
			slog.Info("空标签树已注入默认标签树（defaultTagsV1）", "component", "boot")
		}
	}
	if !flagDone("defaultMetaTreeV1") {
		// v0.21 双树（2026-10-25）：全新部署注入来源标签树种子；已有树永不触碰
		inserted, err := r.EnsureDefaultMetaTagTree(ctx)
		if err != nil {
			return err
		}
		if err := setFlag("defaultMetaTreeV1"); err != nil {
			return err
		}
		if inserted {
			slog.Info("空来源标签树已注入默认种子（defaultMetaTreeV1）", "component", "boot")
		}
	}
	return nil
}

// contentMdTargets v0.8 回迁目标：集合 → {HTML 字段, md 字段}（settings 单文档双字段单独处理）。
var contentMdTargets = []struct{ coll, htmlField, mdField string }{
	{"problems", "contentHtml", "statement"},
	{"contests", "introHtml", "intro"},
	{"exams", "introHtml", "intro"},
	{"solutions", "contentHtml", "content"},
	{"assignments", "introHtml", "intro"},
	{"classes", "introHtml", "intro"},
}

// migrateContentMd v0.8 编辑器推倒重来（Vditor 回归）：存量 HTML 富文本字段一次性转回 md。
// 「编辑即迁移」语义下 HTML 是编辑后的新内容，转换结果覆盖 md 字段后删除 HTML 字段；
// bson.M 原始读写不经过结构体（结构体届时才删字段）。幂等：无 HTML 字段的文档天然跳过，
// Bootstrap 在服务流量前执行，无并发写竞争。
func (r *Repo) migrateContentMd(ctx context.Context) error {
	convert := func(coll *mongo.Collection, htmlField, mdField string) (int, error) {
		cursor, err := coll.Find(ctx,
			bson.M{htmlField: bson.M{"$exists": true, "$ne": ""}},
			options.Find().SetProjection(bson.M{"_id": 1, htmlField: 1}))
		if err != nil {
			return 0, err
		}
		var docs []bson.M
		if err := cursor.All(ctx, &docs); err != nil {
			return 0, err
		}
		for _, d := range docs {
			html, _ := d[htmlField].(string)
			if _, err := coll.UpdateOne(ctx,
				bson.M{"_id": d["_id"]},
				bson.M{
					"$set":   bson.M{mdField: richtext.HTMLToMd(html)},
					"$unset": bson.M{htmlField: ""},
				}); err != nil {
				return 0, err
			}
		}
		return len(docs), nil
	}

	total := 0
	for _, t := range contentMdTargets {
		n, err := convert(r.db.Collection(t.coll), t.htmlField, t.mdField)
		if err != nil {
			return fmt.Errorf("%s.%s: %w", t.coll, t.htmlField, err)
		}
		total += n
	}

	// settings 单文档双字段：homeNotice / backupGuide
	var s bson.M
	err := r.db.Collection("settings").FindOne(ctx, bson.M{"_id": "system"}).Decode(&s)
	if err == nil {
		set, unset := bson.M{}, bson.M{}
		for _, f := range []struct{ html, md string }{
			{"homeNoticeHtml", "homeNotice"}, {"backupGuideHtml", "backupGuide"},
		} {
			if html, ok := s[f.html].(string); ok && html != "" {
				set[f.md] = richtext.HTMLToMd(html)
				unset[f.html] = ""
				total++
			}
		}
		if len(set) > 0 {
			if _, err := r.db.Collection("settings").UpdateOne(ctx,
				bson.M{"_id": "system"}, bson.M{"$set": set, "$unset": unset}); err != nil {
				return err
			}
		}
	} else if !IsNotFound(err) {
		return err
	}
	if total > 0 {
		slog.Info("v0.8 回迁：HTML 富文本已转回 markdown", "component", "boot", "count", total)
	}
	return nil
}

// seedDone 读 meta.migrations 的 seedV1 标记：种子题目只在首次部署播种一次，
// 置位后启动不再播种（此后加题走 make import / 网页建题，见 importer.SeedAll）。
func (r *Repo) seedDone(ctx context.Context) (bool, error) {
	var done bson.M
	err := r.db.Collection("meta").FindOne(ctx, bson.M{"_id": "migrations"}).Decode(&done)
	if IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	b, _ := done["seedV1"].(bool)
	return b, nil
}

// markSeedDone 置位 seedV1（全量播种成功后才调用；中途失败留待下次启动重试）。
func (r *Repo) markSeedDone(ctx context.Context) error {
	meta := r.db.Collection("meta")
	if _, err := meta.InsertOne(ctx, bson.M{"_id": "migrations"}); err != nil && !mongo.IsDuplicateKeyError(err) {
		return err
	}
	_, err := meta.UpdateOne(ctx, bson.M{"_id": "migrations"}, bson.M{"$set": bson.M{"seedV1": true}})
	return err
}

// SeedMarked 读 seedV1 标记（后台种子题面板展示「启动自动播种」状态；写侧由
// SeedDeploy / SeedClear 内部维护，不外放）。
func (r *Repo) SeedMarked(ctx context.Context) (bool, error) { return r.seedDone(ctx) }

// migrateExams 考试拆分迁移：把 contests 里 classId≠0 的班级比赛搬入 exams 集合，
// 其提交的 contestId/contestTitle 同步改名为 examId/examTitle。
func (r *Repo) migrateExams(ctx context.Context) error {
	cursor, err := r.db.Collection("contests").Find(ctx,
		bson.M{"classId": bson.M{"$gt": 0}})
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)
	var rounds []bson.M
	if err := cursor.All(ctx, &rounds); err != nil {
		return err
	}
	for _, doc := range rounds {
		cid, ok := doc["_id"].(int64)
		if !ok {
			continue
		}
		if _, err := r.db.Collection("exams").InsertOne(ctx, doc); err != nil {
			if mongo.IsDuplicateKeyError(err) {
				continue // 已迁移过
			}
			return err
		}
		if _, err := r.submissions.UpdateMany(ctx,
			bson.M{"contestId": cid},
			bson.M{"$rename": bson.M{"contestId": "examId", "contestTitle": "examTitle"}}); err != nil {
			return err
		}
		if _, err := r.db.Collection("contests").DeleteOne(ctx, bson.M{"_id": cid}); err != nil {
			return err
		}
	}
	return nil
}

// migrateAssignments 作业化迁移：每个班级已引用的题目装进一个「默认作业」。
func (r *Repo) migrateAssignments(ctx context.Context) error {
	cursor, err := r.db.Collection("classes").Find(ctx, bson.M{})
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)
	var classes []bson.M
	if err := cursor.All(ctx, &classes); err != nil {
		return err
	}
	for _, doc := range classes {
		cid, ok := doc["_id"].(int64)
		if !ok {
			continue
		}
		raw, _ := doc["problems"].(bson.A)
		pids := make([]int64, 0, len(raw))
		for _, v := range raw {
			switch ref := v.(type) {
			case int64: // 旧格式：纯 pid
				pids = append(pids, ref)
			case bson.M: // {pid, hidden} 引用对象
				if pid, ok := ref["pid"].(int64); ok {
					pids = append(pids, pid)
				}
			case bson.D: // 驱动默认把嵌套文档解码为 bson.D
				for _, e := range ref {
					if e.Key == "pid" {
						if pid, ok := e.Value.(int64); ok {
							pids = append(pids, pid)
						}
					}
				}
			}
		}
		if len(pids) == 0 {
			continue
		}
		id, err := r.nextSeq(ctx, "assignment")
		if err != nil {
			return err
		}
		_, err = r.db.Collection("assignments").InsertOne(ctx, Assignment{
			ID: id, ClassID: cid, Title: "默认作业", Problems: pids, CreatedAt: time.Now(),
		})
		if err != nil {
			return err
		}
		_, _ = r.db.Collection("classes").UpdateOne(ctx,
			bson.M{"_id": cid}, bson.M{"$set": bson.M{"problems": bson.A{}}})
	}
	return nil
}

// migrateMemberRoles 班级成员角色迁移：建班人 → owner，其余无角色的 → member。
func (r *Repo) migrateMemberRoles(ctx context.Context) error {
	cursor, err := r.db.Collection("classes").Find(ctx, bson.M{})
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)
	var classes []bson.M
	if err := cursor.All(ctx, &classes); err != nil {
		return err
	}
	for _, doc := range classes {
		cid, ok1 := doc["_id"].(int64)
		owner, ok2 := doc["ownerId"].(int64)
		if !ok1 || !ok2 {
			continue
		}
		if _, err := r.db.Collection("classmembers").UpdateMany(ctx,
			bson.M{"classId": cid, "uid": owner},
			bson.M{"$set": bson.M{"role": ClassRoleOwner}}); err != nil {
			return err
		}
		if _, err := r.db.Collection("classmembers").UpdateMany(ctx,
			bson.M{"classId": cid, "uid": bson.M{"$ne": owner}, "role": bson.M{"$in": bson.A{nil, ""}}},
			bson.M{"$set": bson.M{"role": ClassRoleMember}}); err != nil {
			return err
		}
	}
	return nil
}

// migrateClassRefs 班级引用结构迁移：旧 []int64 → []{pid, hidden:false}。
func (r *Repo) migrateClassRefs(ctx context.Context) error {
	// 只挑 problems 第一个元素仍是标量的旧文档
	filter := bson.M{"problems.0": bson.M{"$type": bson.A{"long", "int", "double", "decimal"}}}
	cursor, err := r.db.Collection("classes").Find(ctx, filter)
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		var doc bson.M
		if err := cursor.Decode(&doc); err != nil {
			return err
		}
		raw, _ := doc["problems"].(bson.A)
		refs := make(bson.A, 0, len(raw))
		for _, v := range raw {
			if pid, ok := v.(int64); ok {
				refs = append(refs, ClassProblemRef{PID: pid})
			}
		}
		if _, err := r.db.Collection("classes").UpdateOne(ctx,
			bson.M{"_id": doc["_id"]},
			bson.M{"$set": bson.M{"problems": refs}}); err != nil {
			return err
		}
	}
	return cursor.Err()
}

// nextSeq 原子自增计数器（_id 不够用时统一从这里取号）。
func (r *Repo) nextSeq(ctx context.Context, name string) (int64, error) {
	var doc struct {
		Seq int64 `bson:"seq"`
	}
	err := r.counters.FindOneAndUpdate(ctx,
		bson.M{"_id": name},
		bson.M{"$inc": bson.M{"seq": 1}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&doc)
	return doc.Seq, err
}

// nextSeqBatch 一次取 n 个连续序号（批量插入用）：返回段落末值，n 条用 [end-n+1, end]。
func (r *Repo) nextSeqBatch(ctx context.Context, name string, n int64) (int64, error) {
	var doc struct {
		Seq int64 `bson:"seq"`
	}
	err := r.counters.FindOneAndUpdate(ctx,
		bson.M{"_id": name},
		bson.M{"$inc": bson.M{"seq": n}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&doc)
	return doc.Seq, err
}

// syncProblemCounter 启动守卫：problem 计数器 $max 到题目集合现存最大 _id。
// 计数器一旦落后（手动修库 / 恢复旧备份），建题会取到已占用的号直接撞 _id（E11000）；
// $max 幂等只会前进不会回退，每次启动跑一遍兜底。题目集合为空时不建计数器文档。
func (r *Repo) syncProblemCounter(ctx context.Context) error {
	var last struct {
		ID int64 `bson:"_id"`
	}
	err := r.problems.FindOne(ctx, bson.M{},
		options.FindOne().SetSort(bson.D{{Key: "_id", Value: -1}}),
	).Decode(&last)
	if IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var before struct {
		Seq int64 `bson:"seq"`
	}
	err = r.counters.FindOneAndUpdate(ctx,
		bson.M{"_id": "problem"},
		bson.M{"$max": bson.M{"seq": last.ID}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.Before),
	).Decode(&before)
	if IsNotFound(err) {
		err = nil // 计数器文档缺失视为 0，本次 $max 已把它拉齐
	}
	if err == nil && before.Seq < last.ID {
		slog.Info("problem 计数器已对齐到最大题目 _id", "component", "boot", "from", before.Seq, "to", last.ID)
	}
	return err
}
