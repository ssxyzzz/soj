package repo

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestAiDebugResultVisibility(t *testing.T) {
	r := openTestRepo(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := r.EnsureAiHintIndexes(ctx); err != nil {
		t.Fatal(err)
	}
	const owner, first, second, stranger = 11, 12, 13, 14
	for _, sid := range []int64{51, 52} {
		seedSub(t, r, bson.M{"_id": sid, "uid": owner, "pid": 100})
	}
	save := func(uid, sid int64, content string) {
		t.Helper()
		if err := r.SaveAiDebugResult(ctx, uid, sid, 100, content); err != nil {
			t.Fatal(err)
		}
	}
	check := func(uid, sid int64, want string) {
		t.Helper()
		got, err := r.GetAiDebugResult(ctx, uid, sid)
		if want == "" {
			if got != nil || !IsNotFound(err) {
				t.Fatalf("uid=%d sid=%d 不应有可见分析，得到 %+v, %v", uid, sid, got, err)
			}
			return
		}
		if err != nil || got.Content != want || !strings.Contains(got.ContentHtml, want) {
			t.Fatalf("uid=%d sid=%d 期望 %q，得到 %+v, %v", uid, sid, want, got, err)
		}
	}

	check(owner, 51, "")
	save(owner, 51, "本人分析")
	check(first, 51, "")
	save(first, 51, "第一份")
	check(first, 51, "第一份")
	check(owner, 51, "第一份")
	check(second, 51, "")
	save(first, 51, "重新生成")
	save(second, 51, "第二份")
	save(second, 52, "另一份提交")
	check(owner, 51, "第二份")
	check(first, 51, "重新生成")
	check(second, 51, "第二份")
	check(stranger, 51, "")
	check(first, 52, "")
	check(owner, 52, "另一份提交")
}
