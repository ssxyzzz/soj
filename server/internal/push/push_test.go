package push

import (
	"errors"
	"reflect"
	"sync"
	"testing"
)

// mustSub 订阅成功并返回句柄（本文件其余用例都远未到上限）。
func mustSub(t *testing.T, h *Hub, info SubInfo) *subscriber {
	t.Helper()
	s, err := h.Subscribe(info)
	if err != nil {
		t.Fatalf("Subscribe %+v: %v", info, err)
	}
	return s
}

// 连接数上限（v0.103）：每人 MaxPerUser 条、全站 MaxTotal 条，到顶即拒不占名额；
// 注销后名额立即可用；注销不存在的句柄不误删别人的名额；并发建连不超限。
func TestHubSubscribeCaps(t *testing.T) {
	h := NewHub(2, 3)
	a1 := mustSub(t, h, SubInfo{UID: 1})
	a2 := mustSub(t, h, SubInfo{UID: 1})
	if s, err := h.Subscribe(SubInfo{UID: 1}); !errors.Is(err, ErrPerUserCap) || s != nil {
		t.Fatalf("本人第 3 条应被拒，得到 (%v, %v)", s, err)
	}
	// 别的账号不受影响；全站第 3 条后整体拒
	mustSub(t, h, SubInfo{UID: 2})
	if s, err := h.Subscribe(SubInfo{UID: 3}); !errors.Is(err, ErrTotalCap) || s != nil {
		t.Fatalf("全站第 4 条应被拒，得到 (%v, %v)", s, err)
	}
	if len(h.all) != 3 || len(h.byUID[1]) != 2 {
		t.Fatalf("被拒的连接不得占名额：all=%d uid1=%d", len(h.all), len(h.byUID[1]))
	}
	// 注销即释放名额；重复注销不释放别人的
	h.Unsubscribe(a1)
	h.Unsubscribe(a1)
	if len(h.all) != 2 {
		t.Fatalf("重复注销不得多释放名额：all=%d", len(h.all))
	}
	s, err := h.Subscribe(SubInfo{UID: 1})
	if err != nil {
		t.Fatalf("注销后本人应能再连：%v", err)
	}
	h.Unsubscribe(s)
	h.Unsubscribe(a2)
	if _, ok := h.byUID[1]; ok {
		t.Fatal("账号最后一条连接注销后应清掉该账号的注册表项")
	}
	// 此后在册只剩账号 2 的一条：全站名额已空出，新账号接得上
	s3, err := h.Subscribe(SubInfo{UID: 3})
	if err != nil || len(h.all) != 2 {
		t.Fatalf("名额释放后新账号应能连上：(%v, %v)，all=%d", s3, err, len(h.all))
	}

	// 默认上限就是产品口径
	if d := Init(); d.maxPerUser != MaxPerUser || d.maxTotal != MaxTotal {
		t.Fatalf("Init 的上限 = (%d, %d)，期望 (%d, %d)", d.maxPerUser, d.maxTotal, MaxPerUser, MaxTotal)
	}
}

func TestHubSubscribeCapsConcurrent(t *testing.T) {
	h := NewHub(10, 25)
	var wg sync.WaitGroup
	var mu sync.Mutex
	okCount := map[int64]int{}
	total := 0
	for i := 0; i < 200; i++ {
		uid := int64(i % 7) // 7 个账号各约 29 次并发建连
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := h.Subscribe(SubInfo{UID: uid})
			if err != nil {
				return
			}
			mu.Lock()
			okCount[uid]++
			total++
			mu.Unlock()
		}()
	}
	wg.Wait()
	for uid, n := range okCount {
		if n > 10 {
			t.Errorf("账号 %d 并发建连成功 %d 条，超过每人上限", uid, n)
		}
	}
	if total > 25 {
		t.Errorf("并发建连成功 %d 条，超过全站上限", total)
	}
	if len(h.all) != total {
		t.Errorf("注册表 %d 条与成功数 %d 不符", len(h.all), total)
	}
}

func TestHubUserFanout(t *testing.T) {
	h := Init()
	a := mustSub(t, h, SubInfo{UID: 1})
	b := mustSub(t, h, SubInfo{UID: 1})
	c := mustSub(t, h, SubInfo{UID: 2})
	defer func() { h.Unsubscribe(a); h.Unsubscribe(b); h.Unsubscribe(c) }()

	ToUser(1, TopicNotify, "x")

	// 同 uid 两个连接各得一份，别的 uid 不收
	for _, s := range []*subscriber{a, b} {
		select {
		case ev := <-s.Events():
			if ev.Topic != TopicNotify || ev.Data != "x" {
				t.Fatalf("载荷不符: %+v", ev)
			}
		default:
			t.Fatal("同 uid 连接未收到事件")
		}
	}
	select {
	case <-c.Events():
		t.Fatal("别的 uid 不应收到")
	default:
	}
}

func TestHubUnsubscribeIdempotent(t *testing.T) {
	h := Init()
	s := mustSub(t, h, SubInfo{UID: 7})
	h.Unsubscribe(s)
	h.Unsubscribe(s) // 二次注销不 panic

	ToUser(7, TopicNotify, 1)
	select {
	case <-s.Events():
		t.Fatal("注销后不应再收事件")
	default:
	}
}

func TestHubBroadcastPermFilter(t *testing.T) {
	h := Init()
	plain := mustSub(t, h, SubInfo{UID: 1, Perms: map[string]bool{}})
	priv := mustSub(t, h, SubInfo{UID: 2, Perms: map[string]bool{"submission.view.all": true}})
	defer func() { h.Unsubscribe(plain); h.Unsubscribe(priv) }()

	ToAll(TopicSubAll, "e1", "submission.view.all")
	ToAll(TopicRace, "e2", "")

	// 无权限连接只应收到全量广播（race），收不到权限过滤广播（suball）
	if ev := <-plain.Events(); ev.Topic != TopicRace {
		t.Fatalf("无权限连接收到的应是全量广播: %+v", ev)
	}
	if ev := <-priv.Events(); ev.Topic != TopicSubAll {
		t.Fatalf("特权连接应先收到过滤广播: %+v", ev)
	}
	// 无 perm 的广播人人有份
	if ev := <-priv.Events(); ev.Topic != TopicRace {
		t.Fatalf("全量广播漏发: %+v", ev)
	}
}

func TestHubSlowClientDropsAndResync(t *testing.T) {
	h := Init()
	s := mustSub(t, h, SubInfo{UID: 1})
	defer h.Unsubscribe(s)

	// 通道容量 64：灌 100 条，只有前 64 条落袋，后续丢帧
	for i := 0; i < 100; i++ {
		ToUser(1, TopicSub, i)
	}
	if len(s.ch) != 64 {
		t.Fatalf("应满容丢弃，通道存量 = %d", len(s.ch))
	}
	if !s.Dropped() {
		t.Fatal("丢帧后应置 resync 标记")
	}
	if s.Dropped() {
		t.Fatal("Dropped 消费即复位")
	}
	// 丢帧期间发布方不阻塞（上面 100 次调用全量返回即为证明）；清空后恢复投递
	for n := len(s.ch); n > 0; n-- { // 非阻塞清空（通道不关闭，不能用 for range）
		<-s.ch
	}
	ToUser(1, TopicSub, "after")
	select {
	case ev := <-s.Events():
		if ev.Data != "after" {
			t.Fatalf("恢复投递载荷不符: %+v", ev)
		}
	default:
		t.Fatal("恢复投递失败")
	}
}

func TestNoInitNoOp(t *testing.T) {
	// std 未指向时包级函数静默 no-op（judge-only 进程路径）
	old := std.Swap(nil)
	defer std.Store(old)
	ToUser(1, TopicNotify, "x")
	ToAll(TopicRace, "x", "")
}

func TestTopicContract(t *testing.T) {
	// 契约：主题名与前端 useEventStream 订阅名逐字对齐，改名必须两端同步
	got := []string{TopicSub, TopicSubAll, TopicNotify, TopicSite, TopicRace, TopicTask, TopicResync}
	want := []string{"sub", "suball", "notify", "site", "race", "task", "resync"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("主题契约漂移: %v", got)
	}
}
