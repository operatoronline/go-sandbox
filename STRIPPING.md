# STRIPPING.md — Upstream Component Analysis

This document catalogs OpenSandbox upstream components that can be removed or deferred
to reduce complexity, binary size, and attack surface for Operator Sandbox.

> **⚠️ Analysis only.** No code has been deleted. This is a planning artifact.

---

## Summary

| Category | Directory/Files | Estimated Size | Strip Priority | Complexity Reduction |
|----------|----------------|---------------|----------------|---------------------|
| Kubernetes runtime | `kubernetes/` | ~31 MB | 🔴 High | Major — removes CRDs, controllers, scheduler, Helm charts |
| Non-Go/Python SDKs | `sdks/*/csharp/`, `sdks/*/javascript/`, `sdks/*/kotlin/` | ~3.5 MB | 🔴 High | Moderate — removes 4 language SDKs, build tooling |
| RL training examples | `examples/rl-training/` | ~200 KB | 🟡 Medium | Low — example code only |
| Enterprise examples | `examples/{vscode,desktop,chrome,playwright}/` | ~1.5 MB | 🟡 Medium | Low — example code, but reduces maintenance surface |
| Complex networking | `components/egress/`, `components/ingress/` | ~800 KB | 🟠 Medium-High | Moderate — can replace with simpler Docker network policies |
| E2E test suites | `tests/{csharp,java,javascript}/` | ~700 KB | 🟡 Medium | Low — test code for removed SDKs |
| Documentation site | `docs/.vitepress/`, `docs/package.json` | ~200 KB | 🟢 Low | Minimal — docs build tooling |
| OSEPs (proposals) | `oseps/` | ~50 KB | 🟢 Low | Minimal — design docs |
| Scripts | `scripts/{csharp,java,javascript}-e2e.sh` | ~10 KB | 🟢 Low | Minimal |

**Total estimated reduction: ~38 MB (~85% of non-git repo size)**

---

## Detailed Analysis

### 1. Kubernetes Runtime (`kubernetes/`) — 🔴 STRIP

**Size:** 31 MB (largest single component)
**What it contains:**
- Custom Resource Definitions (CRDs) for Sandbox objects
- Kubernetes controller-manager (`cmd/controller/`)
- Task executor (`cmd/task-executor/`)
- Scheduler with bin-packing and spread algorithms
- Helm charts for server, controller, and umbrella install
- E2E tests for k8s runtime, task execution
- Go module with extensive k8s dependencies (`client-go`, `controller-runtime`, etc.)

**Why strip:**
- Operator-OS uses Docker-only for v1. Kubernetes adds massive dependency weight.
- Controller/scheduler logic is irrelevant for single-host Docker deployments.
- k8s Go dependencies alone add significant compile time and binary size.

**Risk:** None for v1. Can be re-integrated when multi-node scheduling is needed.

**Estimated complexity reduction:** ~15,000 lines of Go, ~50 k8s-specific dependencies.

---

### 2. Non-Go/Python SDKs (`sdks/`) — 🔴 STRIP

**Size:** ~3.5 MB
**What it contains:**
- `sdks/sandbox/csharp/` — C#/.NET SDK
- `sdks/sandbox/javascript/` — TypeScript/JS SDK
- `sdks/sandbox/kotlin/` — Kotlin/JVM SDK
- `sdks/code-interpreter/csharp/` — C# code interpreter SDK
- `sdks/code-interpreter/javascript/` — JS code interpreter SDK
- `sdks/code-interpreter/kotlin/` — Kotlin code interpreter SDK
- `sdks/mcp/` — MCP server SDK
- Build tooling: `pnpm-workspace.yaml`, `tsconfig.base.json`, `eslint.base.mjs`

**Why strip:**
- Operator-OS is Go-native. The integration layer (`pkg/operator/`) provides the Go API.
- Python SDK may be useful for scripting/testing — keep `sdks/sandbox/python/` and `sdks/code-interpreter/python/`.
- All other language SDKs are unused overhead.

**Keep:**
- `sdks/sandbox/python/`
- `sdks/code-interpreter/python/`

---

### 3. RL Training Examples (`examples/rl-training/`) — 🟡 STRIP

**Size:** ~200 KB
**What it contains:**
- Reinforcement learning training harness
- Gym-like environment wrappers for sandboxed execution
- Training scripts and configs

**Why strip:** Not relevant to Operator-OS agent execution use case.

---

### 4. Enterprise/Desktop Examples — 🟡 STRIP

**Directories:**
- `examples/vscode/` — VS Code remote development in sandbox
- `examples/desktop/` — Full desktop environment (VNC)
- `examples/chrome/` — Chrome browser in sandbox
- `examples/playwright/` — Playwright browser automation
- `examples/docker-pvc-volume-mount/` — K8s PVC examples
- `examples/host-volume-mount/` — Host volume mount examples
- `examples/aio-sandbox/` — All-in-one sandbox example

**Size:** ~1.5 MB combined

**Why strip:** GUI/browser sandboxes are out of scope for Operator-OS v1 (code execution focus).

**Keep:**
- `examples/agent-sandbox/` — Directly relevant
- `examples/code-interpreter/` — Core use case
- `examples/openclaw/` — Reference integration

---

### 5. Complex Networking Components — 🟠 DEFER

**Directories:**
- `components/egress/` — DNS-aware egress proxy with nftables rules, FQDN allowlists
- `components/ingress/` — Reverse proxy ingress gateway with routing strategies

**Size:** ~800 KB combined

**Why defer:**
- Operator Sandbox v1 uses simple Docker network isolation (bridge + no external access by default).
- Egress component adds DNS interception and nftables management — overkill for single-host.
- Ingress gateway handles multi-sandbox routing — unnecessary when pool manager handles assignment.

**Keep:** `components/execd/` — The in-container execution daemon is essential.

**Migration path:** Replace with Docker `--network=none` + explicit `--add-host` for allowed endpoints.

---

### 6. Language-Specific E2E Tests — 🟡 STRIP (follows SDK removal)

**Directories:**
- `tests/csharp/` — C# E2E tests
- `tests/java/` — Java E2E tests  
- `tests/javascript/` — JavaScript E2E tests
- `scripts/csharp-e2e.sh`, `scripts/java-e2e.sh`, `scripts/javascript-e2e.sh`

**Size:** ~700 KB

**Keep:** `tests/python/` — Matches retained Python SDK.

---

### 7. Documentation Site Build (`docs/`) — 🟢 LOW PRIORITY

**Files:** `.vitepress/`, `package.json`, `pnpm-lock.yaml`

**Why strip:** Vitepress build tooling is unnecessary; we maintain docs as Markdown.

**Keep:** All `.md` files in `docs/` for reference.

---

## Recommended Strip Order

1. **Phase 1 (immediate):** `kubernetes/` — Biggest win, cleanest separation
2. **Phase 2 (with SDK consolidation):** Non-Python SDKs + their tests + build tooling
3. **Phase 3 (networking simplification):** `components/egress/`, `components/ingress/` → Docker native
4. **Phase 4 (cleanup):** Unused examples, OSEPs, doc build tooling

## Post-Strip Estimated Size

| Component | Size |
|-----------|------|
| `components/execd/` | ~400 KB |
| `components/internal/` | ~50 KB |
| `server/` | ~1.1 MB |
| `sdks/` (Python only) | ~400 KB |
| `pkg/operator/` (new) | ~50 KB |
| `examples/` (kept) | ~500 KB |
| `docs/` (markdown only) | ~100 KB |
| **Total** | **~2.6 MB** |

**Reduction: ~38 MB → ~2.6 MB (93% reduction)**
