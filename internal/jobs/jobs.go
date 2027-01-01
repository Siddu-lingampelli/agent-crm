// Package jobs provides a bounded in-process worker pool.
package jobs

import (
	"context"
	"errors"
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	Workers   int
	QueueSize int
}
type job struct {
	name   string
	run    func(context.Context)
	runErr func(context.Context) error
}
type Pool struct {
	cfg        Config
	log        *slog.Logger
	mu         sync.Mutex
	closed     bool
	stopped    bool
	queue      chan job
	done       chan struct{}
	ctx        context.Context
	cancel     context.CancelFunc
	processing atomic.Int64
	enqueued   atomic.Int64
	completed  atomic.Int64
	failed     atomic.Int64
}

func New(cfg Config, log *slog.Logger) *Pool {
	if cfg.Workers <= 0 {
		cfg.Workers = 4
	}
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = 256
	}
	if log == nil {
		log = slog.Default()
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &Pool{cfg: cfg, log: log, queue: make(chan job, cfg.QueueSize), done: make(chan struct{}), ctx: ctx, cancel: cancel}
	var workers sync.WaitGroup
	for range cfg.Workers {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for task := range p.queue {
				if p.ctx.Err() != nil {
					p.failed.Add(1)
					p.log.Warn("background job dropped during shutdown", "name", task.name)
					continue
				}
				p.run(task)
			}
		}()
	}
	go func() { workers.Wait(); close(p.done) }()
	return p
}
func (p *Pool) run(task job) {
	p.processing.Add(1)
	defer p.processing.Add(-1)
	defer func() {
		if recovered := recover(); recovered != nil {
			p.failed.Add(1)
			p.log.Error("background job panicked", "name", task.name, "panic", recovered, "stack", string(debug.Stack()))
		}
	}()
	if task.runErr != nil {
		if err := task.runErr(p.ctx); err != nil {
			p.failed.Add(1)
			p.log.Error("background job failed", "name", task.name, "error", err)
			return
		}
		p.completed.Add(1)
		return
	}
	task.run(p.ctx)
	p.completed.Add(1)
}
func (p *Pool) Enqueue(ctx context.Context, name string, run func(context.Context)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if run == nil {
		return errors.New("job callback required")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.New("job pool is closed")
	}
	p.enqueued.Add(1)
	select {
	case p.queue <- job{name: name, run: run}:
		return nil
	default:
		p.enqueued.Add(-1)
		return errors.New("job queue is full")
	}
}

// EnqueueErr queues a job whose returned error increments the failed counter.
func (p *Pool) EnqueueErr(ctx context.Context, name string, run func(context.Context) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if run == nil {
		return errors.New("job callback required")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.New("job pool is closed")
	}
	p.enqueued.Add(1)
	select {
	case p.queue <- job{name: name, runErr: run}:
		return nil
	default:
		p.enqueued.Add(-1)
		return errors.New("job queue is full")
	}
}
func (p *Pool) Status() map[string]any {
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	return map[string]any{"workers": p.cfg.Workers, "queue_size": p.cfg.QueueSize, "closed": closed, "pending": len(p.queue), "enqueued": p.enqueued.Load(), "processing": p.processing.Load(), "completed": p.completed.Load(), "failed": p.failed.Load()}
}
// Counters returns the live job counters for metrics scraping.
func (p *Pool) Counters() (enqueued, completed, failed int64) {
	return p.enqueued.Load(), p.completed.Load(), p.failed.Load()
}
func (p *Pool) Shutdown(ctx context.Context) {
	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return
	}
	if !p.closed {
		p.closed = true
		close(p.queue)
	}
	p.mu.Unlock()
	select {
	case <-p.done:
		p.mu.Lock()
		p.stopped = true
		p.mu.Unlock()
	case <-ctx.Done():
		p.cancel()
		// Wait up to 10s for canceled workers to finish touching SQLite before caller closes DB.
		timer := time.NewTimer(10 * time.Second)
		defer timer.Stop()
		select {
		case <-p.done:
			p.mu.Lock()
			p.stopped = true
			p.mu.Unlock()
		case <-timer.C:
			p.log.Error("job pool shutdown timed out with workers still active; leaving stopped=false")
		}
	}
}
func (p *Pool) Close() error {
	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return nil
	}
	p.mu.Unlock()
	p.cancel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p.Shutdown(ctx)
	return nil
}
