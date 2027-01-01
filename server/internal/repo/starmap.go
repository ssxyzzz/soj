package repo

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// StarScope 进度和题目明细必须使用同一份观察者可见范围。
type StarScope struct {
	IncludeHidden bool
	ExcludeIDs    []int64
}

func (s StarScope) match() bson.M {
	m := bson.M{}
	if !s.IncludeHidden {
		m["hidden"] = bson.M{"$ne": true}
		m["duplicate"] = bson.M{"$ne": true}
	}
	if len(s.ExcludeIDs) > 0 {
		m["_id"] = bson.M{"$nin": s.ExcludeIDs}
	}
	return m
}

type StarNode struct {
	TagID  int64 `bson:"_id" json:"tag_id"`
	Solved int   `bson:"solved" json:"solved"`
	Total  int   `bson:"total" json:"total"`
	Lit    bool  `bson:"-" json:"lit"`
}

// StarMap 在库内按题号合并去重的公开 AC 与可见题目。仅可见题提供标签，
// 因此未发布、隐藏或已删除的题目不会暴露标签。名称和层级由知识树提供。
func (r *Repo) StarMap(ctx context.Context, uid int64, scope StarScope) ([]StarNode, error) {
	visible := scope.match()
	const maxTags = 10000
	pipe := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"uid": uid, "status": StatusAccepted, "published": true}}},
		{{Key: "$group", Value: bson.M{"_id": "$pid", "solved": bson.M{"$max": 1}}}},
		{{Key: "$unionWith", Value: bson.M{
			"coll": "problems", "pipeline": bson.A{
				bson.M{"$match": visible},
				bson.M{"$project": bson.M{"tags": 1}},
			},
		}}},
		{{Key: "$group", Value: bson.M{
			"_id": "$_id", "tags": bson.M{"$max": "$tags"}, "solved": bson.M{"$sum": "$solved"},
		}}},
		{{Key: "$set", Value: bson.M{"tags": bson.M{"$setUnion": bson.A{"$tags", bson.A{}}}}}},
		{{Key: "$unwind", Value: "$tags"}},
		{{Key: "$group", Value: bson.M{
			"_id": "$tags", "solved": bson.M{"$sum": "$solved"}, "total": bson.M{"$sum": 1},
		}}},
		{{Key: "$limit", Value: maxTags + 1}},
	}
	cur, err := r.submissions.Aggregate(ctx, pipe)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	rows := make([]StarNode, 0)
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	if len(rows) > maxTags {
		return nil, fmt.Errorf("星图知识点超过 %d 个", maxTags)
	}
	for i := range rows {
		rows[i].Lit = rows[i].Solved >= 3
	}
	return rows, nil
}

type StarProblem struct {
	PID        int64  `bson:"_id" json:"pid"`
	Title      string `bson:"title" json:"title"`
	Difficulty int    `bson:"difficulty" json:"difficulty"`
	Solved     bool   `bson:"solved" json:"solved"`
}

// StarProblems 仅在选中知识点时查询。按主页主人有无公开 AC 筛选后再分页。
func (r *Repo) StarProblems(ctx context.Context, uid, tag int64, scope StarScope, filter string, page, size int) ([]StarProblem, int, error) {
	match := scope.match()
	match["tags"] = tag
	pipe := mongo.Pipeline{
		{{Key: "$match", Value: match}},
		{{Key: "$project", Value: bson.M{"title": 1, "difficulty": bson.M{"$ifNull": bson.A{"$difficulty", 3}}}}},
		{{Key: "$lookup", Value: bson.M{
			"from": "submissions", "localField": "_id", "foreignField": "pid", "as": "ac",
			"pipeline": bson.A{
				bson.M{"$match": bson.M{"uid": uid, "status": StatusAccepted, "published": true}},
				bson.M{"$limit": 1}, bson.M{"$project": bson.M{"_id": 1}},
			},
		}}},
		{{Key: "$set", Value: bson.M{"solved": bson.M{"$gt": bson.A{bson.M{"$size": "$ac"}, 0}}}}},
	}
	if filter != "" {
		pipe = append(pipe, bson.D{{Key: "$match", Value: bson.M{"solved": filter == "solved"}}})
	}
	pipe = append(pipe, bson.D{{Key: "$facet", Value: bson.M{
		"count": bson.A{bson.M{"$count": "n"}},
		"items": bson.A{
			bson.M{"$sort": bson.D{{Key: "difficulty", Value: 1}, {Key: "_id", Value: 1}}},
			bson.M{"$skip": (page - 1) * size}, bson.M{"$limit": size},
		},
	}}})
	cur, err := r.problems.Aggregate(ctx, pipe)
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var result struct {
		Count []struct{ N int }
		Items []StarProblem
	}
	if !cur.Next(ctx) {
		return nil, 0, cur.Err()
	}
	if err := cur.Decode(&result); err != nil {
		return nil, 0, err
	}
	total := 0
	if len(result.Count) > 0 {
		total = result.Count[0].N
	}
	return result.Items, total, nil
}
