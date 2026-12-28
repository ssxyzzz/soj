package repo

// 代码查重取数：范围候选提交（瘦字段）→ 批量取码 → 本人历史基线。
// 三条查询都带投影与上限（性能守卫 G1：新增列表查询必须带 SetProjection）。

import (
	"context"
	"errors"
	"sort"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ErrCodeSimTooMany 范围内提交数超过查重上限（调用方提示缩小范围）。
var ErrCodeSimTooMany = errors.New("范围内提交数超过查重上限")

// 上限（变量而非常量：单测里调小验证截断与分批）。
var (
	codeSimStubLimit = 100000 // 范围候选提交数上限
	codeSimBatch     = 1000   // 批量取码每批的提交数
	codeSimHistoryN  = 10     // 风格基线每人最多取的历史份数
)

// CodeSimFilter 查重范围的过滤条件。作业必须同时限定人和题。
// 作业范围：UIDs = 班级成员、PIDs = 作业题目、PublishedOnly = true；
// 场次范围：RoundKind / RoundID 指定本场（含未公开提交）。
type CodeSimFilter struct {
	UIDs          []int64
	PIDs          []int64
	PublishedOnly bool
	RoundKind     string
	RoundID       int64
}

// codeSimLive 比对对象 = 支持的语言、已出结果、成绩未被取消（排队中 / 判题中 / 取消评测 / 取消成绩都不算）。
func codeSimLive() bson.M {
	return bson.M{
		"lang":           bson.M{"$in": []string{"c", "cpp", "python3"}},
		"status":         bson.M{"$nin": []string{StatusPending, StatusJudging, StatusCancelled}},
		"scoreCancelled": bson.M{"$ne": true},
	}
}

// CodeSimStubs 范围内的候选提交摘要（uid / uname / pid / lang / 状态 / 时间，不含代码），按提交号升序。
// 超过 codeSimStubLimit 返回 ErrCodeSimTooMany。
func (r *Repo) CodeSimStubs(ctx context.Context, f CodeSimFilter) ([]*Submission, error) {
	// 空作业或空班级没有候选，不能跳过其中一个条件而扩大查询范围。
	if f.RoundKind == "" && (len(f.UIDs) == 0 || len(f.PIDs) == 0) {
		return []*Submission{}, nil
	}
	filter := codeSimLive()
	if len(f.UIDs) > 0 {
		filter["uid"] = bson.M{"$in": f.UIDs}
	}
	if len(f.PIDs) > 0 {
		filter["pid"] = bson.M{"$in": f.PIDs}
	}
	if f.PublishedOnly {
		filter["published"] = true
	}
	if f.RoundKind != "" {
		filter[roundsIDField(f.RoundKind)] = f.RoundID
	}
	cursor, err := r.submissions.Find(ctx, filter,
		options.Find().
			SetProjection(bson.M{"uid": 1, "uname": 1, "pid": 1, "lang": 1, "status": 1, "createdAt": 1}).
			SetSort(bson.D{{Key: "_id", Value: 1}}).
			SetLimit(int64(codeSimStubLimit)+1))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	list := make([]*Submission, 0)
	if err := cursor.All(ctx, &list); err != nil {
		return nil, err
	}
	if len(list) > codeSimStubLimit {
		return nil, ErrCodeSimTooMany
	}
	return list, nil
}

// CodeSimCodes 按提交号批量取码（先按号排序再分批，每批 codeSimBatch 条），出参按提交号升序；不存在的号跳过。
func (r *Repo) CodeSimCodes(ctx context.Context, ids []int64) ([]*Submission, error) {
	ids = append([]int64(nil), ids...)
	sort.Slice(ids, func(a, b int) bool { return ids[a] < ids[b] })
	out := make([]*Submission, 0, len(ids))
	for start := 0; start < len(ids); start += codeSimBatch {
		end := min(start+codeSimBatch, len(ids))
		cursor, err := r.submissions.Find(ctx, bson.M{"_id": bson.M{"$in": ids[start:end]}},
			options.Find().
				SetProjection(bson.M{"uid": 1, "uname": 1, "pid": 1, "lang": 1, "code": 1, "status": 1, "createdAt": 1, "scoreCancelled": 1}).
				SetSort(bson.D{{Key: "_id", Value: 1}}))
		if err != nil {
			return nil, err
		}
		var batch []*Submission
		if err := cursor.All(ctx, &batch); err != nil {
			cursor.Close(ctx)
			return nil, err
		}
		cursor.Close(ctx)
		out = append(out, batch...)
	}
	return out, nil
}

// CodeSimHistory 某生在 before 之前的最近若干份已公开提交（可限定语言），供风格基线。
func (r *Repo) CodeSimHistory(ctx context.Context, uid int64, langs []string, before time.Time) ([]*Submission, error) {
	filter := codeSimLive()
	filter["uid"] = uid
	filter["published"] = true
	if len(langs) > 0 {
		filter["lang"] = bson.M{"$in": langs}
	}
	if !before.IsZero() {
		filter["createdAt"] = bson.M{"$lt": before}
	}
	cursor, err := r.submissions.Find(ctx, filter,
		options.Find().
			SetProjection(bson.M{"lang": 1, "code": 1}).
			SetSort(bson.D{{Key: "_id", Value: -1}}).
			SetLimit(int64(codeSimHistoryN)))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	list := make([]*Submission, 0)
	if err := cursor.All(ctx, &list); err != nil {
		return nil, err
	}
	return list, nil
}
