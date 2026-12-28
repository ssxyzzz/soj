package server

import (
	"fmt"
	"runtime/debug"
	"sync"
)

// concurrently 请求路径里把几段互不依赖的取数并发发出：全部返回后才继续，总耗时 = 最慢的
// 一段，而不是各段相加。每段只写自己的变量、只读入参；先后关系由 WaitGroup 的 Wait 给出，
// 调用方在它返回之后再读结果。段数是调用处写死的常量（两三段），不随请求数据增长。
// 取数都带 ctx，上游取消即返回，不会留下挂起的 goroutine 拖住请求。
//
// 段内 panic 不会就地扩散：独立 goroutine 里的 panic 没人接会让整个进程退出，所以先在这里
// 接住并记下出事时的栈，等各段都返回后交回调用方 goroutine 再抛——由 gin 的 Recovery 兜成
// 一次 500，与取数还串行在请求 goroutine 里时同一口径。
func concurrently(fns ...func()) {
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		panics []string
	)
	wg.Add(len(fns))
	for _, fn := range fns {
		go func() {
			defer wg.Done()
			defer func() {
				if p := recover(); p != nil {
					mu.Lock()
					panics = append(panics, fmt.Sprintf("取数段 panic: %v\n%s", p, debug.Stack()))
					mu.Unlock()
				}
			}()
			fn()
		}()
	}
	wg.Wait()
	if len(panics) > 0 {
		panic(panics[0])
	}
}
