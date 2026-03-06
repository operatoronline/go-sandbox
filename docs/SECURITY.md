# Security

> Isolation guarantees and threat model for Operator Sandbox

## Threat Model

### Attacker Profile

The primary threat is **untrusted code execution** — AI agents may generate and execute
arbitrary code supplied by users, LLM outputs, or external data sources. We assume:

- Code inside a sandbox is **fully untrusted**
- Attackers have **arbitrary code execution** within the sandbox
- Attackers may attempt **container escape**, **data exfiltration**, **resource exhaustion**, or **lateral movement**
- The orchestrator (Operator-OS) and Docker host are **trusted**

### Assets to Protect

| Asset | Priority | Threat |
|-------|----------|--------|
| Host system | Critical | Container escape, privilege escalation |
| Other sandboxes | Critical | Lateral movement, data theft between tenants |
| Docker daemon | Critical | Socket access → full host control |
| Network | High | Data exfiltration, C2 communication, crypto mining |
| Host resources | High | CPU/memory/disk exhaustion (DoS) |
| Sandbox data | Medium | Data persistence across sandbox reuse |

## Defense Layers

### Layer 1: Linux Namespaces (Container Isolation)

Every sandbox runs in a separate Docker container with full namespace isolation:

| Namespace | Protection |
|-----------|-----------|
| **PID** | Sandbox cannot see or signal host/other-sandbox processes |
| **NET** | Isolated network stack; `--network=none` by default |
| **MNT** | Separate mount tree; no access to host filesystem |
| **UTS** | Separate hostname |
| **IPC** | Isolated shared memory, semaphores, message queues |
| **USER** | Process runs as non-root (UID 1000) inside container |

### Layer 2: Resource Limits (cgroups v2)

Prevents resource exhaustion attacks:

| Resource | Limit | Enforcement |
|----------|-------|-------------|
| Memory | 128 MB – 2 GB (tier) | `memory.max` cgroup; OOM kill on exceed |
| CPU | 0.5 – 4 cores (tier) | `cpu.max` cgroup; throttled, not killed |
| PIDs | 64 processes | `pids.max` cgroup; fork bomb prevention |
| Disk | 256 MB – 4 GB (tier) | tmpfs size or storage quota |
| Open files | 1024 | `RLIMIT_NOFILE` |
| Wall time | 15s – 5min (tier) | Context deadline + SIGKILL |

### Layer 3: Network Isolation

Default configuration: **zero network access**.

```
[security.network]
default_deny = true
allow_dns = false
internal_only = true
```

- Containers use `--network=none` — no network interfaces except loopback
- No DNS resolution capability
- No egress to internet or internal services
- Network can be selectively enabled per-tier (Pro tier) with host allowlists

### Layer 4: Filesystem Hardening

```
[security.filesystem]
read_only_root = true
writable_paths = ["/tmp", "/workspace", "/home"]
tmpfs_size = "64m"
max_file_size = 52428800  # 50 MB
```

- Root filesystem is mounted read-only
- Only `/tmp`, `/workspace`, `/home` are writable (tmpfs)
- No access to host paths (no bind mounts by default)
- File size limits prevent disk exhaustion

### Layer 5: Capability Dropping

All Linux capabilities are dropped:

```
[security.process]
drop_capabilities = ["ALL"]
no_new_privileges = true
```

This prevents:
- `CAP_NET_RAW` — Raw socket creation
- `CAP_SYS_ADMIN` — Mount, namespace, cgroup manipulation
- `CAP_SYS_PTRACE` — Process tracing
- `CAP_DAC_OVERRIDE` — Bypassing file permissions
- All other capabilities

`no_new_privileges` prevents setuid/setgid binaries from gaining privileges.

### Layer 6: Seccomp Profile

Docker's default seccomp profile blocks ~44 dangerous syscalls including:

- `mount`, `umount` — Filesystem manipulation
- `reboot` — System reboot
- `kexec_load` — Kernel replacement
- `init_module`, `delete_module` — Kernel module manipulation
- `pivot_root` — Root filesystem change
- `swapon`, `swapoff` — Swap manipulation

A stricter custom profile can further restrict syscalls to a minimal allowlist.

### Layer 7: gVisor (Optional)

When enabled, gVisor (runsc) provides an additional isolation layer:

- **Application-level kernel**: Intercepts all syscalls from user processes
- **Reduced kernel attack surface**: Only ~20 host syscalls needed vs ~300+ for runc
- **Memory isolation**: Separate address space from host kernel
- **Syscall filtering**: Application syscalls handled in userspace

```toml
[security.gvisor]
enabled = true
platform = "systrap"  # Best performance
network = "sandbox"   # Sandboxed network stack
```

**Recommendation**: Enable gVisor for production deployments processing untrusted code.

## Known Limitations

### Docker Socket Access

The orchestrator container requires Docker socket access (`/var/run/docker.sock`)
to manage sandbox containers. This is a privileged operation:

- **Mitigation**: The orchestrator is trusted code, not user-controlled
- **Mitigation**: Sandbox containers do NOT have Docker socket access
- **Future**: Consider rootless Docker or Podman for reduced privilege

### Container Escape (Kernel Vulnerabilities)

Standard runc containers share the host kernel. A kernel vulnerability could
allow container escape:

- **Mitigation**: gVisor reduces kernel attack surface by ~15x
- **Mitigation**: Keep host kernel updated
- **Mitigation**: Use minimal base images to reduce exploit tooling

### Data Persistence Between Reuse

When sandboxes are recycled in the pool, residual data may exist:

- **Mitigation**: Clean `/workspace` and `/tmp` on recycle
- **Mitigation**: Use fresh containers (disable recycling) for sensitive workloads
- **Future**: Filesystem snapshots for instant clean-state restoration

### Side-Channel Attacks

Timing and resource-based side channels exist in shared-kernel environments:

- **Mitigation**: gVisor reduces observable side channels
- **Mitigation**: CPU and memory limits reduce information leakage
- **Acceptance**: Side channels are low-priority vs. direct code execution threats

## Security Configuration Checklist

### Minimum (Development)

- [x] Container isolation (namespaces)
- [x] Resource limits (cgroups)
- [x] Network disabled (`--network=none`)
- [x] Non-root user (UID 1000)
- [x] Default seccomp profile

### Recommended (Production)

- [x] All of Minimum
- [x] gVisor enabled
- [x] Read-only root filesystem
- [x] All capabilities dropped
- [x] `no_new_privileges` enabled
- [x] Sandbox recycling disabled (fresh containers)
- [x] Host kernel hardened and updated
- [x] Docker socket access minimized

### Maximum (Regulatory/Compliance)

- [x] All of Recommended
- [x] Custom seccomp profile (strict allowlist)
- [x] Separate Docker daemon per tenant
- [x] Encrypted container storage
- [x] Audit logging for all sandbox operations
- [x] Container image signing and verification
