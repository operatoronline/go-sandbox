// Copyright 2026 Operator Online.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package operator provides the Operator-OS integration layer for sandboxed
// code execution. It exposes a high-level, agent-native API for creating,
// managing, and destroying isolated execution environments.
package operator

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"
)

// Sandbox represents an active, isolated execution environment.
// A Sandbox is bound to a single language runtime and has a defined
// lifecycle: created → running → destroyed.
//
// Sandboxes are not safe for concurrent use from multiple goroutines
// unless explicitly documented. Use the Pool to manage sandbox lifecycles.
type Sandbox struct {
	// ID is the unique identifier for this sandbox (container ID).
	ID string

	// Language is the runtime language this sandbox was created for.
	Language Language

	// State is the current lifecycle state.
	State SandboxState

	// CreatedAt is the time this sandbox was created.
	CreatedAt time.Time

	// Config is the resolved configuration for this sandbox.
	Config *SandboxConfig

	// mu protects state transitions.
	mu sync.Mutex

	// containerID is the Docker container ID backing this sandbox.
	containerID string

	// workDir is the working directory inside the container.
	workDir string
}

// SandboxState represents the lifecycle state of a sandbox.
type SandboxState int

const (
	// StateCreating indicates the sandbox container is being created.
	StateCreating SandboxState = iota

	// StateReady indicates the sandbox is ready to accept commands.
	StateReady

	// StateRunning indicates the sandbox is actively executing a command.
	StateRunning

	// StateDestroying indicates the sandbox is being torn down.
	StateDestroying

	// StateDestroyed indicates the sandbox has been fully cleaned up.
	StateDestroyed
)

func (s SandboxState) String() string {
	switch s {
	case StateCreating:
		return "creating"
	case StateReady:
		return "ready"
	case StateRunning:
		return "running"
	case StateDestroying:
		return "destroying"
	case StateDestroyed:
		return "destroyed"
	default:
		return "unknown"
	}
}

// ExecResult holds the result of a command or code execution.
type ExecResult struct {
	// ExitCode is the process exit code. 0 indicates success.
	ExitCode int

	// Stdout contains the standard output of the execution.
	Stdout string

	// Stderr contains the standard error output of the execution.
	Stderr string

	// Duration is how long the execution took.
	Duration time.Duration

	// TimedOut indicates whether the execution was killed due to timeout.
	TimedOut bool
}

// Success returns true if the execution completed with exit code 0.
func (r *ExecResult) Success() bool {
	return r.ExitCode == 0 && !r.TimedOut
}

// Agent provides the primary interface for AI agents to interact with
// sandboxed execution environments. It wraps a Pool and exposes
// high-level operations.
type Agent struct {
	pool   *Pool
	config *Config
}

// NewAgent creates a new Agent with the given configuration.
// The Agent manages a pool of sandboxes and provides the high-level
// API for agent interactions.
func NewAgent(cfg *Config) (*Agent, error) {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	pool := NewPool(cfg)

	return &Agent{
		pool:   pool,
		config: cfg,
	}, nil
}

// CreateSandbox creates a new sandbox for the specified language runtime.
// The sandbox is ready for use when this method returns.
//
// Options can override default timeout, memory, and CPU limits.
// The returned Sandbox must be destroyed via Destroy when no longer needed.
func (a *Agent) CreateSandbox(ctx context.Context, lang Language, opts ...SandboxOption) (*Sandbox, error) {
	sandboxCfg := a.config.SandboxConfigFor(lang)
	for _, opt := range opts {
		opt(sandboxCfg)
	}

	sandbox := &Sandbox{
		Language:  lang,
		State:     StateCreating,
		CreatedAt: time.Now(),
		Config:    sandboxCfg,
		workDir:   "/workspace",
	}

	// TODO: Create Docker container with sandboxCfg constraints.
	// - Pull/verify image from Languages registry
	// - Apply resource limits (memory, CPU, disk)
	// - Apply security policies (network, filesystem, seccomp)
	// - Start execd inside the container
	// - Wait for health check

	sandbox.mu.Lock()
	sandbox.State = StateReady
	sandbox.mu.Unlock()

	return sandbox, nil
}

// Execute runs a shell command inside the sandbox.
// The command is executed via /bin/sh -c in the sandbox's working directory.
func (a *Agent) Execute(ctx context.Context, sandbox *Sandbox, command string) (*ExecResult, error) {
	if err := sandbox.ensureReady(); err != nil {
		return nil, err
	}

	sandbox.mu.Lock()
	sandbox.State = StateRunning
	sandbox.mu.Unlock()

	defer func() {
		sandbox.mu.Lock()
		sandbox.State = StateReady
		sandbox.mu.Unlock()
	}()

	start := time.Now()

	// TODO: Execute command via execd gRPC/HTTP API inside the container.
	// - Apply timeout from sandbox.Config.ExecTimeout
	// - Stream stdout/stderr
	// - Capture exit code
	// - Handle OOM kills and signal deaths

	_ = start

	return &ExecResult{
		ExitCode: 0,
		Duration: time.Since(start),
	}, nil
}

// RunCode executes source code in the sandbox's language runtime.
// The code is written to a temporary file and executed with the
// appropriate interpreter/compiler.
func (a *Agent) RunCode(ctx context.Context, sandbox *Sandbox, lang Language, code string) (*ExecResult, error) {
	runtime, ok := GetRuntime(lang)
	if !ok {
		return nil, fmt.Errorf("unsupported language: %s", lang)
	}

	// Write code to temp file inside sandbox.
	filename := fmt.Sprintf("/tmp/exec%s", runtime.Extension)
	if err := a.writeFileInternal(ctx, sandbox, filename, []byte(code)); err != nil {
		return nil, fmt.Errorf("failed to write code file: %w", err)
	}

	// Build the execution command.
	cmd := fmt.Sprintf("%s %s", runtime.ExecCommand, filename)
	return a.Execute(ctx, sandbox, cmd)
}

// ReadFile reads the contents of a file inside the sandbox.
func (a *Agent) ReadFile(ctx context.Context, sandbox *Sandbox, path string) ([]byte, error) {
	if err := sandbox.ensureReady(); err != nil {
		return nil, err
	}

	// TODO: Read file via execd API or docker cp.
	// - Validate path (no escape from sandbox root)
	// - Handle large files with streaming
	// - Return clear error for missing files

	return nil, fmt.Errorf("not yet implemented")
}

// WriteFile writes data to a file inside the sandbox.
func (a *Agent) WriteFile(ctx context.Context, sandbox *Sandbox, path string, data []byte) error {
	if err := sandbox.ensureReady(); err != nil {
		return err
	}

	return a.writeFileInternal(ctx, sandbox, path, data)
}

func (a *Agent) writeFileInternal(ctx context.Context, sandbox *Sandbox, path string, data []byte) error {
	// TODO: Write file via execd API or docker cp.
	// - Validate path
	// - Check disk quota
	// - Create parent directories as needed

	return nil
}

// InstallPackage installs a package in the sandbox using the language's
// package manager (pip, npm, cargo, go get, etc.).
func (a *Agent) InstallPackage(ctx context.Context, sandbox *Sandbox, packages ...string) (*ExecResult, error) {
	if err := sandbox.ensureReady(); err != nil {
		return nil, err
	}

	runtime, ok := GetRuntime(sandbox.Language)
	if !ok {
		return nil, fmt.Errorf("unsupported language: %s", sandbox.Language)
	}

	if runtime.PackageManager == "" {
		return nil, fmt.Errorf("no package manager for language: %s", sandbox.Language)
	}

	cmd := runtime.PackageManager
	for _, pkg := range packages {
		cmd += " " + pkg
	}

	return a.Execute(ctx, sandbox, cmd)
}

// GetOutput returns a streaming reader for the sandbox's stdout/stderr.
// This is useful for long-running processes where the agent wants to
// observe output in real-time.
func (a *Agent) GetOutput(ctx context.Context, sandbox *Sandbox) (io.ReadCloser, error) {
	if err := sandbox.ensureReady(); err != nil {
		return nil, err
	}

	// TODO: Attach to container stdout/stderr stream via Docker API.

	return nil, fmt.Errorf("not yet implemented")
}

// Destroy terminates and cleans up a sandbox. After Destroy returns,
// the sandbox is no longer usable.
func (a *Agent) Destroy(ctx context.Context, sandbox *Sandbox) error {
	sandbox.mu.Lock()
	if sandbox.State == StateDestroyed || sandbox.State == StateDestroying {
		sandbox.mu.Unlock()
		return nil
	}
	sandbox.State = StateDestroying
	sandbox.mu.Unlock()

	// TODO: Stop and remove the Docker container.
	// - Kill running processes
	// - Remove container
	// - Clean up volumes
	// - Remove from pool tracking

	sandbox.mu.Lock()
	sandbox.State = StateDestroyed
	sandbox.mu.Unlock()

	return nil
}

// Shutdown gracefully shuts down the Agent, destroying all active sandboxes
// and stopping the pool.
func (a *Agent) Shutdown(ctx context.Context) error {
	return a.pool.Shutdown(ctx)
}

// ensureReady returns an error if the sandbox is not in the Ready or Running state.
func (s *Sandbox) ensureReady() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch s.State {
	case StateReady, StateRunning:
		return nil
	case StateDestroyed, StateDestroying:
		return fmt.Errorf("sandbox %s is destroyed", s.ID)
	case StateCreating:
		return fmt.Errorf("sandbox %s is still being created", s.ID)
	default:
		return fmt.Errorf("sandbox %s is in unexpected state: %s", s.ID, s.State)
	}
}

// SandboxOption configures a sandbox at creation time.
type SandboxOption func(*SandboxConfig)

// WithTimeout sets the maximum execution timeout for commands in this sandbox.
func WithTimeout(d time.Duration) SandboxOption {
	return func(cfg *SandboxConfig) {
		cfg.ExecTimeout = d
	}
}

// WithMemoryLimit sets the memory limit for the sandbox container.
func WithMemoryLimit(bytes int64) SandboxOption {
	return func(cfg *SandboxConfig) {
		cfg.MemoryLimit = bytes
	}
}

// WithCPULimit sets the CPU limit (in millicores) for the sandbox container.
func WithCPULimit(millicores int) SandboxOption {
	return func(cfg *SandboxConfig) {
		cfg.CPULimit = millicores
	}
}

// WithNetworkAccess enables or disables network access for the sandbox.
func WithNetworkAccess(enabled bool) SandboxOption {
	return func(cfg *SandboxConfig) {
		cfg.NetworkEnabled = enabled
	}
}

// WithWorkDir sets the working directory inside the sandbox.
func WithWorkDir(dir string) SandboxOption {
	return func(cfg *SandboxConfig) {
		cfg.WorkDir = dir
	}
}
