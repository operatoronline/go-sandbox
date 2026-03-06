// Copyright 2026 Operator Online.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0

package operator

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// Pool manages a pool of pre-warmed sandbox containers for fast acquisition.
// It maintains per-language queues of ready sandboxes and handles lifecycle
// management including creation, health checking, and garbage collection.
type Pool struct {
	config *Config

	// mu protects all pool state.
	mu sync.Mutex

	// ready holds pre-warmed sandboxes keyed by language.
	ready map[Language][]*Sandbox

	// active tracks all sandboxes currently in use.
	active map[string]*Sandbox

	// totalActive is the count of all sandboxes (ready + active).
	totalActive int

	// stopCh signals background goroutines to stop.
	stopCh chan struct{}

	// wg tracks background goroutines.
	wg sync.WaitGroup

	// closed indicates the pool has been shut down.
	closed bool

	// logger for pool operations.
	logger *slog.Logger
}

// PoolStats contains runtime statistics about the pool.
type PoolStats struct {
	// ReadyByLanguage is the count of pre-warmed sandboxes per language.
	ReadyByLanguage map[Language]int

	// ActiveCount is the number of sandboxes currently in use.
	ActiveCount int

	// TotalCount is the total number of sandboxes (ready + active).
	TotalCount int

	// MaxCapacity is the maximum number of concurrent sandboxes allowed.
	MaxCapacity int
}

// NewPool creates a new sandbox pool with the given configuration.
// The pool starts background goroutines for pre-warming and garbage collection.
func NewPool(cfg *Config) *Pool {
	if cfg == nil {
		cfg = DefaultConfig()
	}

	p := &Pool{
		config: cfg,
		ready:  make(map[Language][]*Sandbox),
		active: make(map[string]*Sandbox),
		stopCh: make(chan struct{}),
		logger: slog.Default().With("component", "sandbox-pool"),
	}

	// Start background maintenance.
	p.wg.Add(2)
	go p.preWarmLoop()
	go p.reapLoop()

	return p
}

// Acquire obtains a sandbox for the specified language. If a pre-warmed
// sandbox is available, it is returned immediately. Otherwise, a new
// sandbox is created on-demand.
//
// The caller must call Release when done with the sandbox.
func (p *Pool) Acquire(ctx context.Context, lang Language) (*Sandbox, error) {
	p.mu.Lock()

	if p.closed {
		p.mu.Unlock()
		return nil, fmt.Errorf("pool is shut down")
	}

	// Check capacity.
	if p.totalActive >= p.config.Pool.MaxTotal {
		p.mu.Unlock()
		return nil, fmt.Errorf("pool capacity exhausted (%d/%d)", p.totalActive, p.config.Pool.MaxTotal)
	}

	// Try to acquire a pre-warmed sandbox.
	if queue, ok := p.ready[lang]; ok && len(queue) > 0 {
		sandbox := queue[len(queue)-1]
		p.ready[lang] = queue[:len(queue)-1]
		p.active[sandbox.ID] = sandbox
		p.mu.Unlock()

		p.logger.Info("acquired pre-warmed sandbox",
			"sandbox_id", sandbox.ID,
			"language", lang,
		)
		return sandbox, nil
	}

	p.totalActive++
	p.mu.Unlock()

	// Create on-demand.
	sandbox, err := p.createSandbox(ctx, lang)
	if err != nil {
		p.mu.Lock()
		p.totalActive--
		p.mu.Unlock()
		return nil, fmt.Errorf("failed to create sandbox: %w", err)
	}

	p.mu.Lock()
	p.active[sandbox.ID] = sandbox
	p.mu.Unlock()

	p.logger.Info("created on-demand sandbox",
		"sandbox_id", sandbox.ID,
		"language", lang,
	)

	return sandbox, nil
}

// Release returns a sandbox to the pool. If the pool has capacity for
// pre-warmed sandboxes of this language, the sandbox is recycled.
// Otherwise, it is destroyed.
func (p *Pool) Release(sandbox *Sandbox) {
	if sandbox == nil {
		return
	}

	p.mu.Lock()
	delete(p.active, sandbox.ID)

	if p.closed {
		p.totalActive--
		p.mu.Unlock()
		p.destroySandbox(sandbox)
		return
	}

	// Check if we should recycle or destroy.
	langCfg := p.config.Pool.LanguageConfig(sandbox.Language)
	queue := p.ready[sandbox.Language]

	if len(queue) < langCfg.MinReady {
		// Recycle: reset sandbox state and add back to ready queue.
		p.ready[sandbox.Language] = append(queue, sandbox)
		p.mu.Unlock()
		p.logger.Debug("recycled sandbox", "sandbox_id", sandbox.ID, "language", sandbox.Language)
		return
	}

	p.totalActive--
	p.mu.Unlock()

	// Destroy: pool has enough pre-warmed sandboxes.
	p.destroySandbox(sandbox)
}

// Stats returns current pool statistics.
func (p *Pool) Stats() PoolStats {
	p.mu.Lock()
	defer p.mu.Unlock()

	stats := PoolStats{
		ReadyByLanguage: make(map[Language]int),
		ActiveCount:     len(p.active),
		TotalCount:      p.totalActive,
		MaxCapacity:     p.config.Pool.MaxTotal,
	}

	for lang, queue := range p.ready {
		stats.ReadyByLanguage[lang] = len(queue)
	}

	return stats
}

// Shutdown gracefully shuts down the pool, destroying all sandboxes.
// It blocks until all sandboxes are cleaned up or the context is cancelled.
func (p *Pool) Shutdown(ctx context.Context) error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	close(p.stopCh)

	// Collect all sandboxes to destroy.
	var toDestroy []*Sandbox
	for _, queue := range p.ready {
		toDestroy = append(toDestroy, queue...)
	}
	for _, sandbox := range p.active {
		toDestroy = append(toDestroy, sandbox...)
	}
	p.ready = make(map[Language][]*Sandbox)
	p.active = make(map[string]*Sandbox)
	p.totalActive = 0
	p.mu.Unlock()

	// Destroy all sandboxes concurrently.
	var destroyWg sync.WaitGroup
	for _, sb := range toDestroy {
		destroyWg.Add(1)
		go func(s *Sandbox) {
			defer destroyWg.Done()
			p.destroySandbox(s)
		}(sb)
	}

	// Wait for destruction with context timeout.
	done := make(chan struct{})
	go func() {
		destroyWg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		p.logger.Warn("shutdown timed out, some sandboxes may not be cleaned up")
	}

	// Wait for background goroutines.
	p.wg.Wait()

	return nil
}

// preWarmLoop periodically ensures the minimum number of ready sandboxes
// are available for each configured language.
func (p *Pool) preWarmLoop() {
	defer p.wg.Done()

	ticker := time.NewTicker(p.config.Pool.PreWarmInterval)
	defer ticker.Stop()

	for {
		select {
		case <-p.stopCh:
			return
		case <-ticker.C:
			p.preWarm()
		}
	}
}

// preWarm creates sandboxes to fill the minimum ready pool for each language.
func (p *Pool) preWarm() {
	for _, lang := range p.config.Pool.Languages {
		langCfg := p.config.Pool.LanguageConfig(lang)

		p.mu.Lock()
		currentReady := len(p.ready[lang])
		needed := langCfg.MinReady - currentReady
		canCreate := p.config.Pool.MaxTotal - p.totalActive

		if needed <= 0 || canCreate <= 0 {
			p.mu.Unlock()
			continue
		}

		if needed > canCreate {
			needed = canCreate
		}
		p.totalActive += needed
		p.mu.Unlock()

		for i := 0; i < needed; i++ {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			sandbox, err := p.createSandbox(ctx, lang)
			cancel()

			if err != nil {
				p.logger.Error("pre-warm failed",
					"language", lang,
					"error", err,
				)
				p.mu.Lock()
				p.totalActive--
				p.mu.Unlock()
				continue
			}

			p.mu.Lock()
			p.ready[lang] = append(p.ready[lang], sandbox)
			p.mu.Unlock()

			p.logger.Debug("pre-warmed sandbox",
				"sandbox_id", sandbox.ID,
				"language", lang,
			)
		}
	}
}

// reapLoop periodically removes idle sandboxes that have exceeded their TTL.
func (p *Pool) reapLoop() {
	defer p.wg.Done()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-p.stopCh:
			return
		case <-ticker.C:
			p.reapIdle()
		}
	}
}

// reapIdle removes sandboxes from the ready pool that have exceeded their idle TTL.
func (p *Pool) reapIdle() {
	p.mu.Lock()

	var toDestroy []*Sandbox

	for lang, queue := range p.ready {
		langCfg := p.config.Pool.LanguageConfig(lang)
		var kept []*Sandbox

		for _, sb := range queue {
			age := time.Since(sb.CreatedAt)
			if age > langCfg.MaxIdleTTL && len(kept) >= langCfg.MinReady {
				toDestroy = append(toDestroy, sb)
				p.totalActive--
			} else {
				kept = append(kept, sb)
			}
		}
		p.ready[lang] = kept
	}
	p.mu.Unlock()

	for _, sb := range toDestroy {
		p.destroySandbox(sb)
	}
}

// createSandbox creates a new sandbox container for the given language.
func (p *Pool) createSandbox(ctx context.Context, lang Language) (*Sandbox, error) {
	runtime, ok := GetRuntime(lang)
	if !ok {
		return nil, fmt.Errorf("unsupported language: %s", lang)
	}

	sandboxCfg := p.config.SandboxConfigFor(lang)

	sandbox := &Sandbox{
		ID:        generateID(),
		Language:  lang,
		State:     StateCreating,
		CreatedAt: time.Now(),
		Config:    sandboxCfg,
		workDir:   "/workspace",
	}

	// TODO: Docker container creation.
	// docker.ContainerCreate(ctx, &container.Config{
	//     Image: runtime.Image,
	//     Cmd:   []string{runtime.EntryPoint},
	//     ...
	// }, &container.HostConfig{
	//     Resources: container.Resources{
	//         Memory:   sandboxCfg.MemoryLimit,
	//         NanoCPUs: int64(sandboxCfg.CPULimit) * 1e6,
	//     },
	//     SecurityOpt: securityPolicies(sandboxCfg),
	//     NetworkMode: networkMode(sandboxCfg),
	// }, ...)

	_ = runtime

	sandbox.State = StateReady
	return sandbox, nil
}

// destroySandbox removes a sandbox container and cleans up resources.
func (p *Pool) destroySandbox(sb *Sandbox) {
	sb.mu.Lock()
	sb.State = StateDestroying
	sb.mu.Unlock()

	// TODO: Docker container removal.
	// docker.ContainerStop(ctx, sb.containerID, ...)
	// docker.ContainerRemove(ctx, sb.containerID, ...)

	sb.mu.Lock()
	sb.State = StateDestroyed
	sb.mu.Unlock()

	p.logger.Debug("destroyed sandbox", "sandbox_id", sb.ID)
}

// generateID creates a unique sandbox identifier.
func generateID() string {
	return fmt.Sprintf("sb-%d", time.Now().UnixNano())
}
