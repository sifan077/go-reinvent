package pool

import "sync/atomic"

// Stats 是协程池统计信息的快照。
type Stats struct {
	TotalSubmitted int64 // 累计提交任务数
	TotalCompleted int64 // 累计完成任务数（不含 panic）
	TotalPanicked  int64 // 累计 panic 次数
	Running        int   // 当前执行中的任务数
	Waiting        int   // 队列中等待的任务数
	Size           int   // 当前目标 worker 数
}

// stats 内部持有原子计数器，用于并发安全的统计。
type stats struct {
	totalSubmitted atomic.Int64
	totalCompleted atomic.Int64
	totalPanicked  atomic.Int64
}

func (s *stats) snapshot() Stats {
	return Stats{
		TotalSubmitted: s.totalSubmitted.Load(),
		TotalCompleted: s.totalCompleted.Load(),
		TotalPanicked:  s.totalPanicked.Load(),
	}
}
