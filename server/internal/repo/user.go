package repo

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"soj/internal/auth"
)

// 全局角色（见 DEVELOPMENT.md 权限系统）：决定能做什么。
// guest 即未登录，不落库。
const (
	RoleDefault = "default" // 默认权限：提交代码、加入班级
	RoleAdmin   = "admin"   // 班级级管理：建题/建班/管班/办赛/看全部提交/重测
	RoleRoot    = "root"    // 系统级管理：建用户、封禁、全局管理
)

// ValidRole 合法性改为查 roles 集合（见 role.go）；此处只保留角色常量与初始管理员保护。

// InitialAdminID 初始管理员（Bootstrap 创建的 admin 账号）固定 ID；
// 其 root 角色受保护不可修改，防止误降权把自己锁在 root 之外。
const InitialAdminID int64 = 1

// CodeFormat 的零值对应默认格式。Python 使用独立固定样式。
type CodeFormat struct {
	IndentOnly       bool `bson:"indentOnly" json:"indentOnly"`
	AttachBrace      bool `bson:"attachBrace" json:"attachBrace"`
	CompactOperators bool `bson:"compactOperators" json:"compactOperators"`
	CompactKeywords  bool `bson:"compactKeywords" json:"compactKeywords"`
	CompactCommas    bool `bson:"compactCommas" json:"compactCommas"`
	KeepBlankLines   bool `bson:"keepBlankLines" json:"keepBlankLines"`
}

// UserPrefs 用户偏好（v0.4.8 个人设置）：跟随账号存储，前端消费。
// CodeTemplates 按语言各存一套（key 为判题语言 id）；空串表示该语言用系统默认模板。
type UserPrefs struct {
	DefaultLang   string            `bson:"defaultLang,omitempty" json:"defaultLang,omitempty"`
	CodeTemplates map[string]string `bson:"codeTemplates,omitempty" json:"codeTemplates,omitempty"`
	Autocomplete  *bool             `bson:"autocomplete,omitempty" json:"autocomplete,omitempty"` // 代码自动补全（默认关闭；等级 ≥ 系统设置阈值方可显式开启，阈值默认 Lv.4）
	CodeFont      string            `bson:"codeFont,omitempty" json:"codeFont,omitempty"`         // 代码编辑器字体：Consolas / Menlo / Monaco，空为 Consolas
	CodeFontSize  int               `bson:"codeFontSize,omitempty" json:"codeFontSize,omitempty"` // 编辑器字号 px（12-48），0 为默认 14
	CodeWrap      bool              `bson:"codeWrap,omitempty" json:"codeWrap"`
	CodeFormat    *CodeFormat       `bson:"codeFormat,omitempty" json:"codeFormat,omitempty"`
	MdEditMode    string            `bson:"mdEditMode,omitempty" json:"mdEditMode,omitempty"` // Markdown 编辑器模式：split / source（v0.52 起两模式），空为 split；存量 wysiwyg/ir/sv 由前端读时归一 split（v0.8.1 引入，v0.52 收敛）
	// MdTheme（Vditor 内容主题）随 v0.52 编辑器内芯换血退役：预览恒站内 .soj-md 真实排版，存量库值不再读写
	// 通知邮件转发（v0.24）：开通的类型列表（NotifyMailCategories 子集），空 = 全关（默认）。
	// 仅 1:1 互动类支持邮件；发布/广播类是扇出，不做邮件。
	NotifyEmail []string `bson:"notifyEmail,omitempty" json:"notifyEmail,omitempty"`
}

type User struct {
	ID           int64      `bson:"_id"`
	Username     string     `bson:"uname"`
	PasswordHash string     `bson:"pwdHash"`
	Nickname     string     `bson:"nickname"`
	Role         string     `bson:"role"`
	CreatedAt    time.Time  `bson:"createdAt"`
	Gender       string     `bson:"gender,omitempty"` // 性别/学校/年级/地区/QQ：本人自助修改
	School       string     `bson:"school,omitempty"`
	GradeNo      int        `bson:"gradeNo,omitempty"` // 年级档位（v0.34）：0=未设置、1–12=一年级…高三、13=已毕业；显示名见 GradeName
	Region       string     `bson:"region,omitempty"`  // 地区（v0.23）：省市等自由文本，公开主页按开关展示
	QQ           string     `bson:"qq,omitempty"`
	Prefs        *UserPrefs `bson:"prefs,omitempty"`
	// 密码版本（v0.14）：改密/重置 +1，JWT claims 携带签发时的版本，不一致即 401——
	// 改密后所有旧 token 立即失效（全端下线）。存量文档缺字段按 0。
	PwdVer int `bson:"pwdVer,omitempty"`
	// 首登改密提醒：批量建号/管理员建号/管理员重置密码置位（初始密码由他人发放）；
	// 本人改密或主动跳过清除。存量文档缺字段按 false（不提醒）。登录响应与 /me/profile
	// 随载荷下发，前端登录后/刷新后各弹一次，跳过=不再提醒。
	PwdRemind bool `bson:"pwdRemind,omitempty"`
	// 登录失败锁定（v0.14）：连续失败达到阈值锁 lockedUntil；落库重启不丢、管理端可见。
	FailedCount int       `bson:"failedCount,omitempty"`
	LockedUntil time.Time `bson:"lockedUntil,omitempty"`
	// 绑定邮箱/手机（v0.16）：邮箱经注册验证码/绑定流程验证后落库（trim+小写归一）；
	// phone 一并落库但 UI 不启用，等短信通道接入。sparse 唯一索引：空值不占号、非空必唯一。
	Email string `bson:"email,omitempty"`
	Phone string `bson:"phone,omitempty"`
	// 资料公开开关（v0.23）：逐字段控制对外主页可见性；QQ 头像绑定独立于 QQ 号可见性
	ProfileVis *ProfileVis `bson:"profileVis,omitempty"`
	QQAvatar   bool        `bson:"qqAvatar,omitempty"`
	Game       GameStats   `bson:",inline" json:"-"`
	// 未设置时按稀有度展示。空数组表示本人已取消全部佩戴。
	DisplayBadges []string `bson:"displayBadges,omitempty"`
}

// GradeName 年级显示名（档位见 grade.go；未设置返回空串）。
func (u *User) GradeName() string { return GradeName(u.GradeNo) }

// ProfileVis 个人资料对外可见开关：true = 对外公开（公开主页可见），false = 仅自己可见。
// json 标签必须显式小写：gin.H 响应走 encoding/json，无标签会序列化成大写字段名
// （2026-10-27 实锤：设置页回填读到 undefined，开关保存后「看起来被还原」）。
type ProfileVis struct {
	Gender bool `bson:"gender" json:"gender"`
	School bool `bson:"school" json:"school"`
	Grade  bool `bson:"grade" json:"grade"`
	// 地区（v0.23 追加）：指针语义 —— nil = 该键从未写过（本卡上线当天前保存的存量开关文档），
	// 按公开兜底（RegionPublic）；显式 false 才是「仅自己可见」。json 下发 null，前端按非 false 判公开。
	Region *bool `bson:"region,omitempty" json:"region"`
	QQ     bool  `bson:"qq" json:"qq"`
}

// RegionPublic 地区是否对外可见：未写过（nil）视同公开，与学校/年级默认口径一致。
func (v ProfileVis) RegionPublic() bool { return v.Region == nil || *v.Region }

// EffProfileVis 生效开关：存量文档未配置时沿用历史口径——性别/学校/年级/地区公开、QQ 私密。
func (u *User) EffProfileVis() ProfileVis {
	if u.ProfileVis != nil {
		return *u.ProfileVis
	}
	return ProfileVis{Gender: true, School: true, Grade: true, QQ: false}
}

// UpdatePassword 修改密码：写新哈希并 pwdVer+1（原子），所有旧 token 随即失效。
func (r *Repo) UpdatePassword(ctx context.Context, uid int64, passwordHash string) error {
	res, err := r.users.UpdateOne(ctx, bson.M{"_id": uid}, bson.M{
		"$set":   bson.M{"pwdHash": passwordHash},
		"$inc":   bson.M{"pwdVer": 1},
		"$unset": bson.M{"pwdRemind": ""}, // 本人已改密：首登提醒自然解除
	})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return nil
}

// BumpPwdVer 仅递增密码版本（管理员重置密码走 UpdateUser 裸 $set 后补一刀，v0.14）。
func (r *Repo) BumpPwdVer(ctx context.Context, uid int64) error {
	_, err := r.users.UpdateOne(ctx, bson.M{"_id": uid}, bson.M{"$inc": bson.M{"pwdVer": 1}})
	return err
}

// SetPwdRemind 首登改密提醒开关：pending=true 置位（管理员重置密码后，新初始密码
// 由管理员发放、下次登录该提醒），false 清除（用户主动跳过）。
func (r *Repo) SetPwdRemind(ctx context.Context, uid int64, pending bool) error {
	up := bson.M{"$unset": bson.M{"pwdRemind": ""}}
	if pending {
		up = bson.M{"$set": bson.M{"pwdRemind": true}}
	}
	res, err := r.users.UpdateOne(ctx, bson.M{"_id": uid}, up)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return nil
}

// RecordLoginFailure 记一次登录失败（原子聚合更新）：failedCount+1；达到 maxFail 时
// 计数清零并锁定 lockDur。返回更新后的连续失败次数（锁定触发时为 0）与是否处于锁定。
// ① 锁定时间在 Go 侧算好以字面量传入——更新管道里 $$NOW 不可用（mongo 7 实测报
// "undefined variable: now"）；② 存量用户文档没有 failedCount 字段，$add 缺失字段
// 得 null 且比较恒 false，必须 $ifNull 兜底为 0——两处都曾让锁定整体失效，
// 回归测试见 security_test.go。
func (r *Repo) RecordLoginFailure(ctx context.Context, uid int64, maxFail int, lockDur time.Duration) (failedCount int, locked bool, err error) {
	newCount := bson.D{{Key: "$add", Value: bson.A{
		bson.D{{Key: "$ifNull", Value: bson.A{"$failedCount", 0}}}, 1,
	}}}
	hitMax := bson.D{{Key: "$gte", Value: bson.A{newCount, maxFail}}}
	lockedAt := time.Now().Add(lockDur)
	var u User
	err = r.users.FindOneAndUpdate(ctx, bson.M{"_id": uid}, mongo.Pipeline{
		{{Key: "$set", Value: bson.D{
			{Key: "failedCount", Value: bson.D{{Key: "$cond", Value: bson.A{hitMax, 0, newCount}}}},
			{Key: "lockedUntil", Value: bson.D{{Key: "$cond", Value: bson.A{
				hitMax,
				lockedAt,
				"$lockedUntil",
			}}}},
		}}},
	}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&u)
	if err != nil {
		return 0, false, err
	}
	return u.FailedCount, u.LockedUntil.After(time.Now()), nil
}

// ClearLoginFailures 登录成功后清零失败计数与锁定时间（best-effort，失败不阻断登录）。
func (r *Repo) ClearLoginFailures(ctx context.Context, uid int64) error {
	_, err := r.users.UpdateOne(ctx, bson.M{"_id": uid},
		bson.M{"$set": bson.M{"failedCount": 0, "lockedUntil": time.Time{}}})
	return err
}

func (r *Repo) CreateUser(ctx context.Context, username, passwordHash, nickname, role string) (int64, error) {
	return r.insertAutoUser(ctx, username, func(uid int64) bson.M {
		return bson.M{
			"_id": uid, "uname": username, "pwdHash": passwordHash,
			"nickname": nickname, "role": role, "createdAt": time.Now(),
		}
	})
}

// DefaultUserSeqStart 注册取号起点默认值（后台「注册取号起点」可调，见 SystemSettings.UserSeqStart）。
const DefaultUserSeqStart int64 = 100

// nextUserSeq 自动分配用户 ID（v0.61 按序补空）：从后台设定的「注册取号起点」起
// 扫描 users 实际占用，返回最小空缺号——随机注册、手动指定 ID、改 ID 留下的空洞
// 按序回填（100,101,103 → 下一个 102），号段连满则取 max+1。起点以下号段（root 等
// 种子号）永不参与分配；起点调大即时生效，调小按新起点重扫（自动号下界语义不变）。
func (r *Repo) nextUserSeq(ctx context.Context) (int64, error) {
	start := DefaultUserSeqStart
	if s, err := r.GetSystemSettings(ctx); err == nil {
		start = s.UserSeqStartVal()
	}
	ids, err := r.peekUserSeqs(ctx, start, 1)
	if err != nil {
		return 0, err
	}
	return ids[0], nil
}

// peekUserSeqs 一次升序投影扫描返回前 want 个空缺号：洞不足（号段连满）时尾部以
// max+1 顺延补足，恒返回 want 个。自动取号与批量导入预览同一事实源同一口径。
func (r *Repo) peekUserSeqs(ctx context.Context, start, want int64) ([]int64, error) {
	if want <= 0 {
		return nil, nil
	}
	cursor, err := r.users.Find(ctx,
		bson.M{"_id": bson.M{"$gte": start}},
		options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}).SetProjection(bson.M{"_id": 1}),
	)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	ids := make([]int64, 0, want)
	expect := start // 下一个应存在的号
	for cursor.Next(ctx) && int64(len(ids)) < want {
		var doc struct {
			ID int64 `bson:"_id"`
		}
		if err := cursor.Decode(&doc); err != nil {
			return nil, err
		}
		for doc.ID > expect && int64(len(ids)) < want {
			ids = append(ids, expect)
			expect++
		}
		if doc.ID >= expect {
			expect = doc.ID + 1
		}
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	for int64(len(ids)) < want { // 号段连满（或 want 大于洞数）：尾部顺延
		ids = append(ids, expect)
		expect++
	}
	return ids, nil
}

// PeekUserSeqs 预读前 want 个自动分配的用户 ID（v0.34 花名册预览引入，v0.61 按序
// 补空口径）：id 留空的行在预览阶段预分配空缺号展示，不落库——真正建号走
// CreateUserWithProfile 指定该号；预览与建号之间的并发注册抢占由建号时唯一索引
// 兜底，行失败原因如实展示。
func (r *Repo) PeekUserSeqs(ctx context.Context, want int64) ([]int64, error) {
	start := DefaultUserSeqStart
	if s, err := r.GetSystemSettings(ctx); err == nil {
		start = s.UserSeqStartVal()
	}
	return r.peekUserSeqs(ctx, start, want)
}

// insertAutoUser 自动取号建号（v0.61 按序补空的并发兜底）：并发注册同抢一洞时由
// users 唯一索引兜底，重扫重试（上限 5 次）；用户名撞键不重试，原样上抛走调用方
// 既有口径（注册端「用户名已存在」/管理端撞键分辨提示）。
func (r *Repo) insertAutoUser(ctx context.Context, username string, doc func(uid int64) bson.M) (int64, error) {
	var lastErr error
	for range 5 {
		uid, err := r.nextUserSeq(ctx)
		if err != nil {
			return 0, err
		}
		if _, err = r.users.InsertOne(ctx, doc(uid)); err == nil {
			return uid, nil
		}
		if !mongo.IsDuplicateKeyError(err) {
			return 0, err
		}
		lastErr = err
		if _, _, gerr := r.GetUserByUsername(ctx, username); gerr == nil {
			return 0, err // 用户名已存在：非号段竞态，不重试
		}
	}
	return 0, lastErr
}

// CreateUserWithID 管理端手动指定 ID 建号：占用冲突由 _id/用户名唯一索引兜底；
// 自动取号（v0.61 按序补空）扫描实际占用，天然跳过手动占用的号。
func (r *Repo) CreateUserWithID(ctx context.Context, id int64, username, password, nickname, role string) (int64, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return 0, err
	}
	_, err = r.users.InsertOne(ctx, bson.M{
		"_id": id, "uname": username, "pwdHash": hash,
		"nickname": nickname, "role": role, "createdAt": time.Now(),
		"pwdRemind": true, // 管理员建号：初始密码由管理员发放，首登提醒改密（可跳过）
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// UserProfile 建号时一并落库的资料字段（v0.34 花名册导入；性别/学校/地区为空串不落）。
type UserProfile struct {
	Gender  string
	GradeNo int
	School  string
	Region  string
}

// CreateUserWithProfile 指定 ID + 资料建号（v0.34 批量导入）：CreateUserWithID 的
// 花名册变体，姓名即昵称、性别/年级/学校/地区随号落库。id ≤ 0 时走自动取号
// （老英文模板 username 手填、id 留空的行）。
func (r *Repo) CreateUserWithProfile(ctx context.Context, id int64, username, password, nickname, role string, p UserProfile) (int64, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return 0, err
	}
	build := func(uid int64) bson.M {
		doc := bson.M{
			"_id": uid, "uname": username, "pwdHash": hash,
			"nickname": nickname, "role": role, "createdAt": time.Now(),
			"pwdRemind": true, // 批量建号：初始密码（随机/花名册列）由教师发放，首登提醒改密（可跳过）
		}
		if p.Gender != "" {
			doc["gender"] = p.Gender
		}
		if p.GradeNo > 0 {
			doc["gradeNo"] = p.GradeNo
		}
		if p.School != "" {
			doc["school"] = p.School
		}
		if p.Region != "" {
			doc["region"] = p.Region
		}
		return doc
	}
	if id <= 0 {
		return r.insertAutoUser(ctx, username, build)
	}
	if _, err := r.users.InsertOne(ctx, build(id)); err != nil {
		return 0, err
	}
	return id, nil
}

// CreateUserWithEmail 注册建号（v0.16）：邮箱验证码注册路径——验证通过后带邮箱落库。
func (r *Repo) CreateUserWithEmail(ctx context.Context, username, password, nickname, role, email string) (int64, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return 0, err
	}
	return r.insertAutoUser(ctx, username, func(uid int64) bson.M {
		return bson.M{
			"_id": uid, "uname": username, "pwdHash": hash,
			"nickname": nickname, "role": role, "createdAt": time.Now(),
			"email": email,
		}
	})
}

// GetUserByEmail 按绑定邮箱查用户（找回密码/注册查重）。
func (r *Repo) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	var u User
	err := r.users.FindOne(ctx, bson.M{"email": email}).Decode(&u)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// SetUserEmail 绑定/换绑邮箱（验证通过后调用）。换绑成功前旧值已被读方留存用于通知。
func (r *Repo) SetUserEmail(ctx context.Context, uid int64, email string) error {
	res, err := r.users.UpdateOne(ctx, bson.M{"_id": uid}, bson.M{"$set": bson.M{"email": email}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return nil
}

// UnbindEmail 管理端解绑邮箱（root，学生换邮箱场景）。
func (r *Repo) UnbindEmail(ctx context.Context, uid int64) error {
	res, err := r.users.UpdateOne(ctx, bson.M{"_id": uid}, bson.M{"$unset": bson.M{"email": ""}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return nil
}

// GetUserByUsername 返回用户与密码哈希；未找到时返回 mongo.ErrNoDocuments。
func (r *Repo) GetUserByUsername(ctx context.Context, username string) (*User, string, error) {
	var u User
	err := r.users.FindOne(ctx, bson.M{"uname": username}).Decode(&u)
	if err != nil {
		return nil, "", err
	}
	return &u, u.PasswordHash, nil
}

func (r *Repo) GetUserByID(ctx context.Context, id int64) (*User, error) {
	var u User
	err := r.users.FindOne(ctx, bson.M{"_id": id}).Decode(&u)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// GetUsersByIDs 批量取用户（榜单昵称补齐等场景）。
func (r *Repo) GetUsersByIDs(ctx context.Context, ids []int64) (map[int64]*User, error) {
	out := make(map[int64]*User, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	cursor, err := r.users.Find(ctx,
		bson.M{"_id": bson.M{"$in": ids}},
		options.Find().SetProjection(bson.M{"pwdHash": 0}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		var u User
		if err := cursor.Decode(&u); err != nil {
			return nil, err
		}
		out[u.ID] = &u
	}
	return out, cursor.Err()
}

// LookupUsers 按用户名/昵称子串模糊找账号（提交记录/所有代码的「选手」筛选选人用）：
// 大小写不敏感，按 _id 稳定排序，最多 limit 条。不返回密码哈希。
func (r *Repo) LookupUsers(ctx context.Context, kw string, limit int) ([]*User, error) {
	pat := regexp.QuoteMeta(kw)
	filter := bson.M{"$or": bson.A{
		bson.M{"uname": bson.M{"$regex": pat, "$options": "i"}},
		bson.M{"nickname": bson.M{"$regex": pat, "$options": "i"}},
	}}
	cursor, err := r.users.Find(ctx, filter,
		options.Find().SetProjection(bson.M{"pwdHash": 0}).
			SetSort(bson.D{{Key: "_id", Value: 1}}).
			SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	out := make([]*User, 0)
	if err := cursor.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CreateUserWithPassword 组合密码哈希与建号，供注册与引导使用。
func (r *Repo) CreateUserWithPassword(ctx context.Context, username, password, nickname, role string) (int64, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return 0, err
	}
	return r.CreateUser(ctx, username, hash, nickname, role)
}

// SyncUnameReferences 改名后同步冗余存储的用户名：提交记录（提交列表与比赛榜单
// 共用其 uname 字段）与班级成员（成员列表展示）。引用键恒为 uid，这里只修展示名。
func (r *Repo) SyncUnameReferences(ctx context.Context, uid int64, uname string) error {
	if _, err := r.submissions.UpdateMany(ctx,
		bson.M{"uid": uid},
		bson.M{"$set": bson.M{"uname": uname}}); err != nil {
		return err
	}
	_, err := r.db.Collection("classmembers").UpdateMany(ctx,
		bson.M{"uid": uid},
		bson.M{"$set": bson.M{"uname": uname}})
	return err
}

func IsNotFound(err error) bool { return errors.Is(err, mongo.ErrNoDocuments) }

// ListUsers 管理端用户分页列表（不含密码哈希）；keyword 非空时按用户名/昵称模糊过滤，
// role 非空时只取该角色（管理后台按权限分组展示）。
func (r *Repo) ListUsers(ctx context.Context, page, pageSize int, keyword, role string) ([]*User, int64, error) {
	filter := bson.M{}
	if role != "" {
		filter["role"] = role
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		pattern := regexp.QuoteMeta(kw)
		filter["$or"] = bson.A{
			bson.M{"uname": bson.M{"$regex": pattern, "$options": "i"}},
			bson.M{"nickname": bson.M{"$regex": pattern, "$options": "i"}},
		}
	}
	total, err := r.users.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cursor, err := r.users.Find(ctx, filter,
		options.Find().
			SetProjection(bson.M{"pwdHash": 0}).
			SetSort(bson.D{{Key: "_id", Value: 1}}).
			SetLimit(int64(pageSize)).
			SetSkip(int64((page-1)*pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)
	list := make([]*User, 0)
	if err := cursor.All(ctx, &list); err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// UserPrefsPatch 使用点路径更新，以免不同设备或并行保存覆盖不相关偏好。
type UserPrefsPatch struct {
	DefaultLang   *string            `json:"defaultLang"`
	CodeTemplates *map[string]string `json:"codeTemplates"`
	Autocomplete  *bool              `json:"autocomplete"`
	CodeFont      *string            `json:"codeFont"`
	CodeFontSize  *int               `json:"codeFontSize"`
	CodeWrap      *bool              `json:"codeWrap"`
	CodeFormat    *CodeFormat        `json:"codeFormat"`
	MdEditMode    *string            `json:"mdEditMode"`
}

func (p UserPrefsPatch) setFields(set bson.M) {
	if p.DefaultLang != nil {
		set["prefs.defaultLang"] = *p.DefaultLang
	}
	if p.CodeTemplates != nil {
		set["prefs.codeTemplates"] = *p.CodeTemplates
	}
	if p.Autocomplete != nil {
		set["prefs.autocomplete"] = *p.Autocomplete
	}
	if p.CodeFont != nil {
		set["prefs.codeFont"] = *p.CodeFont
	}
	if p.CodeFontSize != nil {
		set["prefs.codeFontSize"] = *p.CodeFontSize
	}
	if p.CodeWrap != nil {
		set["prefs.codeWrap"] = *p.CodeWrap
	}
	if p.CodeFormat != nil {
		set["prefs.codeFormat"] = *p.CodeFormat
	}
	if p.MdEditMode != nil {
		set["prefs.mdEditMode"] = *p.MdEditMode
	}
}

// UserPatch 用户字段补丁（nil 不动；typed 化同 ListPatch）。
// 覆盖个人资料自助（nickname/gender/school/gradeNo/region/qq/qqAvatar/profileVis/prefs）
// 与管理端（role/uname/pwdHash）及内部点路径（prefsNotifyEmail → prefs.notifyEmail）。
type UserPatch struct {
	Nickname         *string
	Gender           *string
	School           *string
	GradeNo          *int
	Region           *string
	QQ               *string
	QQAvatar         *bool
	ProfileVis       *ProfileVis
	DisplayBadges    *[]string
	Prefs            *UserPrefsPatch
	Role             *string
	Uname            *string
	PwdHash          *string
	PrefsNotifyEmail *[]string // 点路径 prefs.notifyEmail
}

func (p UserPatch) Empty() bool {
	return p.Nickname == nil && p.Gender == nil && p.School == nil && p.GradeNo == nil &&
		p.Region == nil && p.QQ == nil && p.QQAvatar == nil && p.ProfileVis == nil && p.DisplayBadges == nil &&
		(p.Prefs == nil || *p.Prefs == (UserPrefsPatch{})) && p.Role == nil && p.Uname == nil && p.PwdHash == nil &&
		p.PrefsNotifyEmail == nil
}

func (r *Repo) UpdateUser(ctx context.Context, id int64, p UserPatch) error {
	set := bson.M{}
	if p.Nickname != nil {
		set["nickname"] = *p.Nickname
	}
	if p.Gender != nil {
		set["gender"] = *p.Gender
	}
	if p.School != nil {
		set["school"] = *p.School
	}
	if p.GradeNo != nil {
		set["gradeNo"] = *p.GradeNo
	}
	if p.Region != nil {
		set["region"] = *p.Region
	}
	if p.QQ != nil {
		set["qq"] = *p.QQ
	}
	if p.QQAvatar != nil {
		set["qqAvatar"] = *p.QQAvatar
	}
	if p.DisplayBadges != nil {
		set["displayBadges"] = *p.DisplayBadges
	}
	if p.ProfileVis != nil {
		set["profileVis"] = *p.ProfileVis
	}
	if p.Prefs != nil {
		p.Prefs.setFields(set)
	}
	if p.Role != nil {
		set["role"] = *p.Role
	}
	if p.Uname != nil {
		set["uname"] = *p.Uname // User 结构体的 bson 字段名是 uname（勿用 API 字段名）
	}
	if p.PwdHash != nil {
		set["pwdHash"] = *p.PwdHash
	}
	if p.PrefsNotifyEmail != nil {
		set["prefs.notifyEmail"] = *p.PrefsNotifyEmail
	}
	if len(set) == 0 {
		return ErrEmptyPatch
	}
	res, err := r.users.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": set})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return nil
}

// UpdateNotifyEmailPrefs 通知邮件转发偏好（v0.24）：点路径 $set，prefs 子文档缺失时自动创建。
func (r *Repo) UpdateNotifyEmailPrefs(ctx context.Context, id int64, cats []string) error {
	if cats == nil {
		cats = []string{}
	}
	return r.UpdateUser(ctx, id, UserPatch{PrefsNotifyEmail: &cats})
}

// migrateRoles 一次性迁移：v0.3 之前的 user/teacher/admin 角色体系 → default/admin/root。
// 两阶段映射，避免顺序执行时 teacher→admin 再被 admin→root 重复提升。
// 完成标记由 runMigrations 统一管理。
func (r *Repo) migrateRoles(ctx context.Context) error {
	pairs := bson.A{
		bson.M{"from": "user", "to": "__tmp_default"},
		bson.M{"from": "teacher", "to": "__tmp_admin"},
		bson.M{"from": "admin", "to": "__tmp_root"},
		bson.M{"from": "__tmp_default", "to": RoleDefault},
		bson.M{"from": "__tmp_admin", "to": RoleAdmin},
		bson.M{"from": "__tmp_root", "to": RoleRoot},
	}
	for _, p := range pairs {
		m := p.(bson.M)
		if _, err := r.users.UpdateMany(ctx,
			bson.M{"role": m["from"]},
			bson.M{"$set": bson.M{"role": m["to"]}}); err != nil {
			return err
		}
	}
	return nil
}
