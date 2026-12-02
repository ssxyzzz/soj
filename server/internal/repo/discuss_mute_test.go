package repo

// 禁言记录的读写闭环（真 Mongo，本地不可达自动 skip 同 openTestRepo）：_id 必须是读取侧
// 解码得出来的数值号。此前 AddDiscussMute 插入不带 _id，Mongo 自动生成 ObjectId，而
// ActiveDiscussMute / ListActiveDiscussMutes 按 int64 解码——只要有一条例行中的禁言，
// 被禁言者的禁言检查与后台禁言列表就全部 500、禁言也解不了（v0.103 安全加固批真机走查
// 抓出）；存量 ObjectId 主键由 Bootstrap 换成计数器号。

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestDiscussMuteRoundTrip(t *testing.T) {
	r := openTestRepo(t)
	ctx := context.Background()
	if err := r.AddDiscussMute(ctx, 7, 1, "测试禁言", 1); err != nil {
		t.Fatal(err)
	}
	m, err := r.ActiveDiscussMute(ctx, 7) // 修前：ObjectId 解不进 int64，这里报错
	if err != nil || m == nil || m.Reason != "测试禁言" {
		t.Fatalf("ActiveDiscussMute = (%+v, %v)，期望命中禁言", m, err)
	}
	if m.ID <= 0 {
		t.Fatalf("禁言记录 _id 应为正整数号，得到 %d", m.ID)
	}
	list, err := r.ListActiveDiscussMutes(ctx) // 修前：同样解码失败
	if err != nil || len(list) != 1 || list[0].ID != m.ID || list[0].UID != 7 {
		t.Fatalf("ListActiveDiscussMutes = (%+v, %v)，期望恰好这一条", list, err)
	}
	// 未被禁言的账号：nil, nil
	if m, err := r.ActiveDiscussMute(ctx, 8); err != nil || m != nil {
		t.Fatalf("未被禁言的账号 = (%+v, %v)，期望 (nil, nil)", m, err)
	}
	// 解除：截止时间改到当前，之后不再命中
	if err := r.LiftDiscussMute(ctx, m.ID); err != nil {
		t.Fatalf("LiftDiscussMute: %v", err)
	}
	if m, err := r.ActiveDiscussMute(ctx, 7); err != nil || m != nil {
		t.Fatalf("解除后 = (%+v, %v)，期望不再命中", m, err)
	}
}

func TestDiscussMuteLegacyObjectIDMigrated(t *testing.T) {
	r := openTestRepo(t)
	ctx := context.Background()
	// 存量形态：ObjectId 主键（修前的写入结果）
	res, err := r.discussMutes.InsertOne(ctx, bson.M{
		"uid": int64(7), "until": time.Now().Add(time.Hour), "permanent": false,
		"reason": "旧禁言", "byUid": int64(1), "at": time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.ActiveDiscussMute(ctx, 7); err == nil {
		t.Fatal("复现旧病：ObjectId 主键的存量记录应解码失败")
	}

	if err := r.EnsureDiscussIndexes(ctx); err != nil { // Bootstrap 入口，迁移挂在末尾
		t.Fatal(err)
	}
	m, err := r.ActiveDiscussMute(ctx, 7)
	if err != nil || m == nil || m.Reason != "旧禁言" || m.ID <= 0 {
		t.Fatalf("迁移后 ActiveDiscussMute = (%+v, %v)，期望命中且为数值号", m, err)
	}
	if n, err := r.discussMutes.CountDocuments(ctx, bson.M{"_id": res.InsertedID}); err != nil || n != 0 {
		t.Fatalf("旧文档应已删除，剩余 %d（%v）", n, err)
	}
	// 幂等：再跑一遍不多出文档；迁移后的记录可解除
	if err := r.EnsureDiscussIndexes(ctx); err != nil {
		t.Fatal(err)
	}
	if n, err := r.discussMutes.CountDocuments(ctx, bson.M{"uid": int64(7)}); err != nil || n != 1 {
		t.Fatalf("迁移应幂等，uid 7 的记录数 = %d（%v）", n, err)
	}
	if err := r.LiftDiscussMute(ctx, m.ID); err != nil {
		t.Fatalf("迁移后的记录应可解除：%v", err)
	}
}
