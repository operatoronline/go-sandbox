# API Reference

> `pkg/operator` — Agent-facing Go API for Operator Sandbox

## Quick Start

```go
import "github.com/operatoronline/go-sandbox/pkg/operator"

// Create an agent with default config.
agent, err := operator.NewAgent(nil)
if err != nil {
    log.Fatal(err)
}
defer agent.Shutdown(ctx)

// Create a Python sandbox.
sandbox, err := agent.CreateSandbox(ctx, operator.LangPython)
if err != nil {
    log.Fatal(err)
}
defer agent.Destroy(ctx, sandbox)

// Run code.
result, err := agent.RunCode(ctx, sandbox, operator.LangPython, `
import json
data = {"status": "ok", "value": 42}
print(json.dumps(data))
`)
fmt.Println(result.Stdout) // {"status": "ok", "value": 42}
```

---

## Types

### `Agent`

The primary interface for AI agents to interact with sandboxes.

```go
type Agent struct { /* unexported fields */ }
```

#### `NewAgent(cfg *Config) (*Agent, error)`

Creates a new Agent. Pass `nil` for default configuration.

#### `agent.CreateSandbox(ctx, lang, opts...) (*Sandbox, error)`

Creates a new sandbox for the specified language runtime.

**Parameters:**
- `ctx context.Context` — Cancellation context
- `lang Language` — Runtime language (`LangPython`, `LangNode`, `LangGo`, `LangRust`, `LangJava`)
- `opts ...SandboxOption` — Optional overrides

**Options:**
- `WithTimeout(d time.Duration)` — Max execution timeout per command
- `WithMemoryLimit(bytes int64)` — Container memory limit
- `WithCPULimit(millicores int)` — CPU limit (1000 = 1 core)
- `WithNetworkAccess(enabled bool)` — Enable/disable networking
- `WithWorkDir(dir string)` — Working directory inside sandbox

**Returns:** A ready-to-use `*Sandbox` or error.

#### `agent.Execute(ctx, sandbox, command) (*ExecResult, error)`

Runs a shell command inside the sandbox via `/bin/sh -c`.

```go
result, err := agent.Execute(ctx, sandbox, "ls -la /workspace")
```

#### `agent.RunCode(ctx, sandbox, lang, code) (*ExecResult, error)`

Writes source code to a temp file and executes it with the appropriate runtime.

```go
result, err := agent.RunCode(ctx, sandbox, operator.LangPython, `print("hello")`)
```

#### `agent.ReadFile(ctx, sandbox, path) ([]byte, error)`

Reads a file from inside the sandbox.

```go
data, err := agent.ReadFile(ctx, sandbox, "/workspace/output.json")
```

#### `agent.WriteFile(ctx, sandbox, path, data) error`

Writes data to a file inside the sandbox.

```go
err := agent.WriteFile(ctx, sandbox, "/workspace/input.csv", csvData)
```

#### `agent.InstallPackage(ctx, sandbox, packages...) (*ExecResult, error)`

Installs packages using the language's package manager.

```go
result, err := agent.InstallPackage(ctx, sandbox, "numpy", "pandas")
```

Package managers per language:
| Language | Command |
|----------|---------|
| Python | `pip install --quiet` |
| Node.js | `npm install --silent` |
| Go | `go get` |
| Rust | `cargo add` |
| Java | *(none)* |

#### `agent.GetOutput(ctx, sandbox) (io.ReadCloser, error)`

Returns a streaming reader for real-time stdout/stderr output.

#### `agent.Destroy(ctx, sandbox) error`

Terminates and cleans up a sandbox. Idempotent.

#### `agent.Shutdown(ctx) error`

Gracefully shuts down the agent and all sandboxes.

---

### `Sandbox`

Represents an active execution environment.

```go
type Sandbox struct {
    ID        string
    Language  Language
    State     SandboxState
    CreatedAt time.Time
    Config    *SandboxConfig
}
```

**States:** `StateCreating` → `StateReady` → `StateRunning` → `StateReady` → ... → `StateDestroyed`

---

### `ExecResult`

Result of a command or code execution.

```go
type ExecResult struct {
    ExitCode int
    Stdout   string
    Stderr   string
    Duration time.Duration
    TimedOut bool
}
```

#### `result.Success() bool`

Returns `true` if exit code is 0 and execution didn't time out.

---

### `Pool`

Manages pre-warmed sandbox containers.

```go
pool := operator.NewPool(cfg)
defer pool.Shutdown(ctx)

sandbox, err := pool.Acquire(ctx, operator.LangPython)
defer pool.Release(sandbox)

stats := pool.Stats()
```

#### `pool.Acquire(ctx, lang) (*Sandbox, error)`

Obtains a sandbox, preferring pre-warmed containers.

#### `pool.Release(sandbox)`

Returns a sandbox to the pool or destroys it.

#### `pool.Stats() PoolStats`

Returns pool statistics (ready counts, active count, capacity).

#### `pool.Shutdown(ctx) error`

Destroys all sandboxes and stops background goroutines.

---

### `Config`

Top-level configuration. See `config.go` for full type definitions.

```go
cfg := operator.DefaultConfig()

// Customize.
cfg.Pool.MaxTotal = 50
cfg.Docker.Runtime = "runsc" // gVisor
cfg.Security.Network.DefaultDeny = true

agent, err := operator.NewAgent(cfg)
```

Key sections:
- `Server` — API host, port, auth
- `Pool` — Pool sizes, pre-warm intervals, per-language settings
- `Security` — Network, filesystem, process, gVisor, seccomp policies
- `Tiers` — Resource limit tiers (free, standard, pro)
- `Docker` — Socket, network, runtime, registry

---

### Languages

```go
const (
    LangPython Language = "python"
    LangNode   Language = "node"
    LangGo     Language = "go"
    LangRust   Language = "rust"
    LangJava   Language = "java"
)
```

#### `GetRuntime(lang) (*Runtime, bool)`

Returns the runtime definition (image, exec command, package manager).

#### `ListRuntimes() []*Runtime`

Returns all registered runtimes.

#### `RegisterRuntime(rt *Runtime)`

Registers a custom language runtime.

---

## Error Handling

All methods return errors following Go conventions:

- **Pool exhausted**: `"pool capacity exhausted (20/20)"`
- **Sandbox destroyed**: `"sandbox sb-xxx is destroyed"`
- **Unsupported language**: `"unsupported language: brainfuck"`
- **Timeout**: `ExecResult.TimedOut = true` (not an error — check the result)
- **OOM killed**: Exit code 137, stderr contains OOM message

## Thread Safety

- `Agent` methods are safe for concurrent use.
- `Pool` methods are safe for concurrent use.
- Individual `Sandbox` structs should not be used concurrently (acquire → use → release pattern).
