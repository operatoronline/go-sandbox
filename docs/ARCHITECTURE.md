# Architecture

> Operator Sandbox — Secure code execution for AI agents

## Overview

Operator Sandbox provides ephemeral, isolated execution environments for AI agents.
Each sandbox is a resource-constrained Docker container running a single language
runtime with an in-container execution daemon (execd).

```
┌─────────────────────────────────────────────────────────────┐
│                      Operator-OS Agent                      │
│                                                             │
│  agent.CreateSandbox() → Execute() → ReadFile() → Destroy()│
├─────────────────────────────────────────────────────────────┤
│                    pkg/operator (Go API)                     │
│  ┌──────────┐  ┌──────────┐  ┌────────────┐  ┌───────────┐ │
│  │ agent.go │  │ pool.go  │  │ config.go  │  │security.go│ │
│  │ (CRUD)   │  │ (pooling)│  │ (tiers)    │  │ (policy)  │ │
│  └────┬─────┘  └────┬─────┘  └────────────┘  └───────────┘ │
├───────┼──────────────┼──────────────────────────────────────┤
│       │         Docker Engine                                │
│       │              │                                       │
│  ┌────▼──────────────▼──────────────────────────────────┐   │
│  │                  Sandbox Pool                         │   │
│  │  ┌──────────┐  ┌──────────┐  ┌──────────┐           │   │
│  │  │ Python   │  │ Node.js  │  │  Go      │  ...      │   │
│  │  │ Container│  │ Container│  │ Container│           │   │
│  │  │ ┌──────┐ │  │ ┌──────┐ │  │ ┌──────┐ │           │   │
│  │  │ │execd │ │  │ │execd │ │  │ │execd │ │           │   │
│  │  │ └──────┘ │  │ └──────┘ │  │ └──────┘ │           │   │
│  │  └──────────┘  └──────────┘  └──────────┘           │   │
│  └──────────────────────────────────────────────────────┘   │
│              (optional gVisor / runsc isolation)              │
└─────────────────────────────────────────────────────────────┘
```

## Sandbox Lifecycle

### States

```
Creating → Ready → Running → Ready → ... → Destroying → Destroyed
                      ↑         │
                      └─────────┘  (multiple executions)
```

| State | Description |
|-------|-------------|
| **Creating** | Container is being pulled/started, execd initializing |
| **Ready** | Sandbox is idle and accepting commands |
| **Running** | A command is actively executing |
| **Destroying** | Container is being stopped and removed |
| **Destroyed** | All resources cleaned up, sandbox is terminal |

### Creation Flow

1. Agent calls `CreateSandbox(ctx, language, options...)`
2. Pool checks for pre-warmed container of the requested language
3. If available: dequeue from ready pool → return immediately (~5ms)
4. If not: create new container on-demand (~1-3s)
   - Pull image if not cached
   - Create container with resource limits
   - Apply security policies (network, seccomp, capabilities)
   - Start execd daemon inside container
   - Wait for health check
5. Sandbox transitions to `Ready` state

### Execution Flow

1. Agent calls `Execute(ctx, sandbox, command)` or `RunCode(ctx, sandbox, lang, code)`
2. For `RunCode`: write source to temp file, build execution command
3. Send command to execd via gRPC/HTTP inside the container
4. execd forks a child process with the command
5. Stdout/stderr are captured and streamed
6. On completion or timeout: collect exit code, return `ExecResult`
7. Sandbox returns to `Ready` state

### Destruction Flow

1. Agent calls `Destroy(ctx, sandbox)` or pool reaps idle sandbox
2. Kill any running processes inside the container
3. Stop the container (SIGTERM → timeout → SIGKILL)
4. Remove the container and associated volumes
5. Update pool accounting

## Pool Management

The pool maintains pre-warmed sandboxes to minimize acquisition latency.

### Pre-warming

- Background goroutine runs every `PreWarmInterval` (default: 10s)
- For each configured language, ensures `MinReady` sandboxes exist
- Respects `MaxTotal` global capacity limit
- Pre-warmed containers run execd idle, consuming ~5MB RAM each

### Acquisition & Release

```
Acquire(lang) ──→ Check ready queue ──→ Found? ──→ Return sandbox
                         │                              
                         └──→ Not found ──→ Create on-demand ──→ Return
                         
Release(sandbox) ──→ Pool needs more ready? ──→ Recycle to queue
                              │
                              └──→ No ──→ Destroy container
```

### Idle Reaping

- Background goroutine runs every 30s
- Removes sandboxes exceeding `MaxIdleTTL` from ready queues
- Preserves at least `MinReady` per language
- Destroyed containers are fully cleaned up

## Resource Management

### Tier System

Resources are allocated based on tiers:

| Tier | Memory | CPU | Disk | Exec Timeout | Sandbox TTL | Languages |
|------|--------|-----|------|-------------|-------------|-----------|
| Free | 128 MB | 0.5 cores | 256 MB | 15s | 5 min | Python, Node |
| Standard | 512 MB | 1 core | 1 GB | 60s | 30 min | + Go, Rust |
| Pro | 2 GB | 4 cores | 4 GB | 5 min | 2 hours | + Java |

### Enforcement

- **Memory**: Docker cgroup `memory.limit_in_bytes`. OOM kills are detected and reported.
- **CPU**: Docker cgroup `cpu.cfs_quota_us` / `cpu.cfs_period_us` (millicores → microseconds).
- **Disk**: Docker storage driver quota or tmpfs size limits.
- **Time**: Execution timeout via context deadline. Sandbox TTL via pool reaping.
- **Processes**: `pids.max` cgroup limit (default: 64).
- **File descriptors**: `RLIMIT_NOFILE` (default: 1024).

## Isolation Model

See [SECURITY.md](SECURITY.md) for the full threat model. Key layers:

1. **Container isolation**: Linux namespaces (pid, net, mount, uts, ipc, user)
2. **Resource limits**: cgroups v2 for memory, CPU, PIDs, I/O
3. **Network isolation**: `--network=none` by default, no egress
4. **Filesystem**: Read-only root, writable `/tmp` and `/workspace` only
5. **Capabilities**: All capabilities dropped
6. **Seccomp**: Default Docker seccomp profile (300+ syscall allowlist)
7. **gVisor** (optional): Application-level kernel for syscall interception

## Component Dependencies

### Required

- **Docker Engine 24+**: Container runtime (the only hard dependency)
- **execd**: In-container execution daemon (from upstream OpenSandbox)

### Optional

- **gVisor (runsc)**: Enhanced isolation via application-level kernel
- **Operator-OS**: Parent orchestration framework

### Removed from Upstream

See [STRIPPING.md](../STRIPPING.md) for the full analysis:
- Kubernetes runtime and controllers
- Non-Go/Python SDKs
- Egress/ingress networking components (replaced by Docker native)
- RL training examples
