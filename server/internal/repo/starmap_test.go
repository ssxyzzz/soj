package repo

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestStarMapVisibilityAndPages(t *testing.T) {
	r := openTestRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for i := int64(1); i <= 7; i++ {
		if _, err := r.problems.InsertOne(ctx, bson.M{"_id": i, "tags": []int64{7, 7}, "difficulty": 8 - i, "hidden": i == 3, "duplicate": i == 4}); err != nil {
			t.Fatal(err)
		}
		insert(t, r, bson.M{"_id": i, "uid": int64(2), "pid": i, "published": i != 2, "status": StatusAccepted})
	}
	insert(t, r, bson.M{"_id": 8, "uid": int64(2), "pid": int64(1), "published": true, "status": StatusAccepted})
	insert(t, r, bson.M{"_id": 9, "uid": int64(1), "pid": int64(2), "published": true, "status": StatusAccepted})
	student := StarScope{ExcludeIDs: []int64{5}}
	for _, tc := range []struct {
		scope         StarScope
		uid           int64
		solved, total int
	}{
		{student, 2, 3, 4}, {StarScope{IncludeHidden: true}, 2, 6, 7}, {student, 9, 0, 4},
	} {
		got, err := r.StarMap(ctx, tc.uid, tc.scope)
		if err != nil || len(got) != 1 || got[0] != (StarNode{TagID: 7, Solved: tc.solved, Total: tc.total, Lit: tc.solved >= 3}) {
			t.Fatalf("星图 %+v, %v", got, err)
		}
	}
	for _, tc := range []struct {
		filter      string
		page, total int
		pid         int64
	}{
		{"", 1, 4, 7}, {"solved", 2, 3, 6}, {"unsolved", 1, 1, 2}, {"solved", 3, 3, 1},
	} {
		got, total, err := r.StarProblems(ctx, 2, 7, student, tc.filter, tc.page, 1)
		if err != nil || total != tc.total || len(got) != 1 || got[0].PID != tc.pid || got[0].Solved != (tc.pid != 2) {
			t.Fatalf("明细 %+v, %d, %v", got, total, err)
		}
	}
}

func TestDisplayBadgesAndGrowth(t *testing.T) {
	r := openTestRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := r.users.InsertOne(ctx, bson.M{"_id": int64(10), "comboCur": 7, "comboBest": 11, "streakDays": 3, "streakBest": 16}); err != nil {
		t.Fatal(err)
	}
	u, err := r.GetUserByID(ctx, 10)
	if err != nil || u.DisplayBadges != nil || u.Game.ComboCur != 7 || u.Game.StreakBest != 16 {
		t.Fatalf("资料读取失败 %v", err)
	}
	for _, badges := range [][]string{{"combo_5", "first_blood"}, {}} {
		if err := r.UpdateUser(ctx, 10, UserPatch{DisplayBadges: &badges}); err != nil {
			t.Fatal(err)
		}
		u, err := r.GetUserByID(ctx, 10)
		if err != nil || u.DisplayBadges == nil || len(u.DisplayBadges) != len(badges) || u.Game.ComboBest != 11 {
			t.Fatalf("佩戴未保存 %v", err)
		}
		for i, v := range badges {
			if u.DisplayBadges[i] != v {
				t.Fatal("顺序不匹配")
			}
		}
	}
}
