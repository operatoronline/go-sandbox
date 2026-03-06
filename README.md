<div align="center">
  <h1>🔒 Operator Sandbox</h1>
  <p><strong>Secure, isolated code execution for AI agents</strong></p>
  <p>Part of the <a href="https://github.com/operatoronline">Operator-OS</a> ecosystem</p>

<p align="center">
  <a href="https://github.com/operatoronline/go-sandbox/actions">
    <img src="https://github.com/operatoronline/go-sandbox/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI Status" />
  </a>
  <a href="https://www.apache.org/licenses/LICENSE-2.0.html">
    <img src="https://img.shields.io/badge/license-Apache%202.0-blue.svg" alt="License" />
  </a>
  <a href="https://golang.org">
    <img src="https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white" alt="Go 1.22+" />
  </a>
  <a href="https://hub.docker.com/r/operatoronline/sandbox">
    <img src="https://img.shields.io/badge/Docker-ready-2496ED?logo=docker&logoColor=white" alt="Docker" />
  </a>
</p>

  <hr />
</div>

**Operator Sandbox** provides AI agents with secure, ephemeral execution environments. Agents can run code, manipulate files, install packages, and interact with shell sessions — all inside resource-controlled, network-isolated containers.

Built for [Operator-OS](https://github.com/operatoronline), the ultra-efficient AI agent operating system.

## Features

- **Agent-native API** — CreateSandbox → Execute → Destroy. Purpose-built for agentic workflows.
- **Multi-language runtimes** — Python, Node.js, Go, Rust, Java with minimal base images.
- **Sandbox pooling** — Pre-warmed containers for sub-second acquisition. Configurable pool sizes per language.
- **Resource controls** — Per-sandbox CPU, memory, disk, and timeout limits. Tier-based quotas.
- **Network isolation** — Default-deny egress with configurable allowlists. Full ingress control.
- **Strong isolation** — Docker containers with optional gVisor (runsc) for defense-in-depth.
- **File I/O** — Read/write files inside sandboxes. Stream output in real-time.
- **Package management** — Install packages (pip, npm, cargo, go get) inside running sandboxes.

## Quick Start

### Prerequisites

- Docker 24+
- Go 1.22+ (for building from source)

### Run with Docker

```bash
docker run -d \
  --name operator-sandbox \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -p 8080:8080 \
  operatoronline/sandbox:latest
```

### Build from Source

```bash
git clone https://github.com/operatoronline/go-sandbox.git
cd go-sandbox
docker build -f Dockerfile.operator -t operator-sandbox .
docker run -d -v /var/run/docker.sock:/var/run/docker.sock -p 8080:8080 operator-sandbox
```

### Use the Go API

```go
import "github.com/operatoronline/go-sandbox/pkg/operator"

cfg := operator.DefaultConfig()
pool := operator.NewPool(cfg)
defer pool.Shutdown(ctx)

sandbox, err := pool.Acquire(ctx, operator.LangPython)
if err != nil {
    log.Fatal(err)
}
defer pool.Release(sandbox)

result, err := sandbox.RunCode(ctx, operator.LangPython, `print("Hello from Operator Sandbox!")`)
fmt.Println(result.Stdout) // Hello from Operator Sandbox!
```

## Architecture

```
┌─────────────────────────────────────────┐
│              Operator-OS Agent           │
├─────────────────────────────────────────┤
│          pkg/operator (Go API)          │
│  ┌─────────┐ ┌──────┐ ┌──────────────┐ │
│  │ agent.go│ │pool.go│ │ security.go  │ │
│  └────┬────┘ └──┬───┘ └──────┬───────┘ │
├───────┼─────────┼────────────┼──────────┤
│       │    Docker Engine      │          │
│  ┌────▼─────────▼────────────▼───────┐  │
│  │  ┌─────┐ ┌─────┐ ┌─────┐         │  │
│  │  │ 🐍  │ │ 📦  │ │ 🦀  │  ...    │  │
│  │  │ Py  │ │Node │ │Rust │         │  │
│  │  └─────┘ └─────┘ └─────┘         │  │
│  │        Sandbox Containers          │  │
│  │    (gVisor / runc isolation)       │  │
│  └────────────────────────────────────┘  │
└─────────────────────────────────────────┘
```

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the full design.

## Documentation

| Document | Description |
|----------|-------------|
| [Architecture](docs/ARCHITECTURE.md) | Sandbox lifecycle, isolation model, resource management |
| [API Reference](docs/API.md) | Agent-facing Go API |
| [Security](docs/SECURITY.md) | Isolation guarantees, threat model |
| [Stripping Guide](STRIPPING.md) | Upstream components analysis for size optimization |

## Project Structure

```
go-sandbox/
├── pkg/operator/          # Operator-OS integration layer (Go)
│   ├── agent.go           # Agent sandbox interface
│   ├── pool.go            # Sandbox pool manager
│   ├── config.go          # Configuration & tier system
│   ├── languages.go       # Runtime definitions
│   └── security.go        # Isolation policies
├── components/            # Upstream sandbox components
│   ├── execd/             # In-container execution daemon
│   ├── egress/            # Network egress control
│   └── ingress/           # Ingress gateway
├── server/                # Upstream Python API server
├── sandboxes/             # Sandbox environment definitions
├── Dockerfile.operator    # Operator-OS optimized image
└── docs/                  # Documentation
```

## Upstream Attribution

Operator Sandbox is a branded fork of [OpenSandbox](https://github.com/alibaba/OpenSandbox) by Alibaba Group.

Licensed under the **Apache License 2.0**. See [LICENSE](LICENSE) for the full text.

Original work © Alibaba Group Holding Ltd. Modifications © Operator Online.

We are grateful to the OpenSandbox team for building an excellent foundation for sandboxed AI execution.

## License

```
Copyright 2025-2026 Alibaba Group Holding Ltd.
Modifications Copyright 2026 Operator Online.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
```
