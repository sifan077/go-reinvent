package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"go-reinvent/pkg/pool"
)

func main() {
	// 1. 基本用法：提交任务到固定大小的池
	fmt.Println("=== 基本用法 ===")
	basicUsage()

	// 2. Future 模式：并发获取结果
	fmt.Println("\n=== Future 模式 ===")
	futureDemo()

	// 3. Panic 捕获
	fmt.Println("\n=== Panic 捕获 ===")
	panicDemo()

	// 4. 超时任务
	fmt.Println("\n=== 超时任务 ===")
	timeoutDemo()

	// 5. 动态扩缩容
	fmt.Println("\n=== 动态扩缩容 ===")
	resizeDemo()

	// 6. 任务统计
	fmt.Println("\n=== 任务统计 ===")
	statsDemo()

	// 7. 接口多态
	fmt.Println("\n=== 接口多态 ===")
	interfaceDemo()

	fmt.Println("\n=== 演示结束 ===")
}

func basicUsage() {
	p := pool.New(3, pool.WithQueueSize(10))

	var count atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		i := i
		p.Submit(func() {
			defer wg.Done()
			fmt.Printf("  task %d running\n", i)
			count.Add(1)
			time.Sleep(50 * time.Millisecond)
		})
	}
	wg.Wait()
	p.Stop()

	fmt.Printf("  共完成 %d 个任务\n", count.Load())
}

func futureDemo() {
	p := pool.New(5)

	// 并发调用 5 个"服务"，收集结果
	futures := make([]*pool.Future[string], 5)
	for i := 0; i < 5; i++ {
		i := i
		futures[i] = pool.SubmitFuture(p, func() (string, error) {
			time.Sleep(time.Duration(20+i*10) * time.Millisecond)
			return fmt.Sprintf("service-%d-response", i), nil
		})
	}

	for _, f := range futures {
		result, err := f.Wait()
		if err != nil {
			fmt.Printf("  error: %v\n", err)
		} else {
			fmt.Printf("  %s\n", result)
		}
	}

	// WaitTimeout 示例
	f := pool.SubmitFuture(p, func() (string, error) {
		time.Sleep(time.Second)
		return "slow-result", nil
	})
	_, err := f.WaitTimeout(50 * time.Millisecond)
	if errors.Is(err, pool.ErrTimeout) {
		fmt.Println("  WaitTimeout: 超时了")
	}

	p.Stop()
}

func panicDemo() {
	p := pool.New(2, pool.WithPanicHandler(func(r any) {
		fmt.Printf("  [PanicHandler] caught: %v\n", r)
	}))

	p.Submit(func() { panic("something went wrong") })
	p.Submit(func() { fmt.Println("  normal task still runs") })

	time.Sleep(100 * time.Millisecond)
	p.Stop()
}

func timeoutDemo() {
	p := pool.New(2)

	// 正常完成
	ok := p.SubmitWithTimeout(func(ctx context.Context) {
		fmt.Println("  task completed before timeout")
	}, 500*time.Millisecond)
	fmt.Printf("  SubmitWithTimeout(normal): %v\n", ok)

	// 超时退出
	ok = p.SubmitWithTimeout(func(ctx context.Context) {
		select {
		case <-ctx.Done():
			fmt.Println("  task detected timeout, exiting")
			return
		case <-time.After(time.Second):
			fmt.Println("  this should not print")
		}
	}, 50*time.Millisecond)
	fmt.Printf("  SubmitWithTimeout(timeout): %v\n", ok)

	time.Sleep(200 * time.Millisecond)
	p.Stop()
}

func resizeDemo() {
	p := pool.New(2, pool.WithQueueSize(50))

	fmt.Printf("  初始: Size=%d\n", p.Size())

	// 扩容
	if err := p.Resize(5); err != nil {
		fmt.Printf("  Resize error: %v\n", err)
	}
	fmt.Printf("  扩容后: Size=%d\n", p.Size())

	// 提交任务验证并发度
	var running atomic.Int32
	var maxConcurrent atomic.Int32
	block := make(chan struct{})
	for i := 0; i < 10; i++ {
		p.Submit(func() {
			cur := running.Add(1)
			for {
				old := maxConcurrent.Load()
				if cur <= old || maxConcurrent.CompareAndSwap(old, cur) {
					break
				}
			}
			<-block
			running.Add(-1)
		})
	}
	time.Sleep(50 * time.Millisecond)
	fmt.Printf("  扩容后最大并发: %d\n", maxConcurrent.Load())
	close(block)

	// 缩容
	if err := p.Resize(2); err != nil {
		fmt.Printf("  Resize error: %v\n", err)
	}
	fmt.Printf("  缩容后: Size=%d\n", p.Size())

	p.Stop()
}

func statsDemo() {
	p := pool.New(3)

	p.Submit(func() { time.Sleep(20 * time.Millisecond) })
	p.Submit(func() { time.Sleep(20 * time.Millisecond) })
	p.Submit(func() { panic("boom") })
	p.TrySubmit(func() {})
	p.SubmitWithTimeout(func(ctx context.Context) {}, time.Second)

	time.Sleep(50 * time.Millisecond)
	s := p.Stats()
	fmt.Printf("  Submitted=%d Completed=%d Panicked=%d Running=%d Waiting=%d Size=%d\n",
		s.TotalSubmitted, s.TotalCompleted, s.TotalPanicked, s.Running, s.Waiting, s.Size)

	p.Stop()

	s = p.Stats()
	fmt.Printf("  Stop后: Submitted=%d Completed=%d Panicked=%d\n",
		s.TotalSubmitted, s.TotalCompleted, s.TotalPanicked)
}

func interfaceDemo() {
	// Pool 接口多态
	var p pool.Pool = pool.New(2)
	p.Submit(func() { fmt.Println("  interface: task submitted") })
	time.Sleep(50 * time.Millisecond)
	fmt.Printf("  interface: Running=%d Size=%d\n", p.Running(), p.Size())
	p.Stop()
}
