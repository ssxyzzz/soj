package repo

import (
	"context"
	"slices"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestDiscussionPromotionMigration(t *testing.T) {
	r := openTestRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := r.runMigrations(ctx, nil, true); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Collection("meta").UpdateOne(ctx, bson.M{"_id": "migrations"},
		bson.M{"$unset": bson.M{"discussPromotePermV1": ""}}); err != nil {
		t.Fatal(err)
	}
	// 模拟拆分前被撤权的管理员和持有旧管理权限的自定义角色。
	for _, role := range []Role{
		{ID: RoleAdmin, Perms: []string{PermDiscussCreate}},
		{ID: "moderator", Perms: []string{PermDiscussManage, PermDiscussRateExempt}},
		{ID: "editor", Perms: []string{PermDiscussEditOthers}},
	} {
		if err := r.CreateRole(ctx, role); err != nil {
			t.Fatal(err)
		}
	}
	migrate := func() {
		t.Helper()
		if err := r.runMigrations(ctx, nil, false); err != nil {
			t.Fatal(err)
		}
	}
	migrate()
	for _, key := range []string{RoleAdmin, "moderator", "editor"} {
		role, err := r.GetRole(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(role.Perms, PermDiscussPromote) != (key == "moderator") {
			t.Errorf("迁移后 %s 的权限异常 %v", key, role.Perms)
		}
	}
	if err := r.UpdateRole(ctx, "moderator", "版主", []string{PermDiscussManage}); err != nil {
		t.Fatal(err)
	}
	migrate()
	role, err := r.GetRole(ctx, "moderator")
	if err != nil || !slices.Equal(role.Perms, []string{PermDiscussManage}) {
		t.Fatalf("已撤回的推荐权被重复补发 %v %v", role, err)
	}
}
