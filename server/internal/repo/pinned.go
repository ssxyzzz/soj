package repo

// 「置顶优先」排序的不变量（题解列表 / 讨论话题列表共用）：置顶 = 文档带 pinned:true，
// 未置顶 = 不带该字段。两处列表都按 pinned 倒序排，而 BSON 排序里 false 高于字段缺失——
// 取消置顶若落 pinned:false，这篇会永久排在未置顶组最前。取消置顶一律 $unset；早期落下的
// false 由下面的归一随启动抹平。

import (
	"context"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// updatePinned 在一次写入中处理置顶和其他管理标记。pinned 为 nil 时保留原值。
func updatePinned(ctx context.Context, col *mongo.Collection, id int64, set bson.M, pinned *bool) error {
	update := bson.M{}
	if pinned != nil {
		if *pinned {
			set["pinned"] = true
		} else {
			update["$unset"] = bson.M{"pinned": ""}
		}
	}
	if len(set) > 0 {
		update["$set"] = set
	}
	res, err := col.UpdateOne(ctx, bson.M{"_id": id}, update)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return nil
}

// NormalizePinned 取消置顶归一：抹除题解与讨论话题里存量的 pinned:false，让这些文档回到
// 各自的时间倒序里（题解按发布时间、话题按最后活跃时间）。幂等，随 Bootstrap 每次启动执行；
// pinned 不在任何索引的首位，是两张小表各一次全表扫描。
func (r *Repo) NormalizePinned(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	targets := []struct {
		col  *mongo.Collection
		name string
	}{
		{r.solutions, "题解"},
		{r.discussions, "讨论话题"},
	}
	for _, t := range targets {
		res, err := t.col.UpdateMany(ctx, bson.M{"pinned": false}, bson.M{"$unset": bson.M{"pinned": ""}})
		if err != nil {
			return err
		}
		if res.ModifiedCount > 0 {
			slog.Info("取消置顶归一：抹除存量 pinned:false", "component", "boot", "target", t.name, "count", res.ModifiedCount)
		}
	}
	return nil
}
