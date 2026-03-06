// Copyright 2026 Operator Online.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0

package operator

import "time"

// SecurityConfig defines the default isolation policies applied to all sandboxes.
type SecurityConfig struct {
	// Network controls network isolation defaults.
	Network NetworkPolicy `json:"network" toml:"network"`

	// Filesystem controls filesystem isolation.
	Filesystem FilesystemPolicy `json:"filesystem" toml:"filesystem"`

	// Process controls process-level isolation.
	Process ProcessPolicy `json:"process" toml:"process"`

	// GVisor controls gVisor (runsc) integration.
	GVisor GVisorConfig `json:"gvisor" toml:"gvisor"`

	// Seccomp controls seccomp profile application.
	Seccomp SeccompConfig `json:"seccomp" toml:"seccomp"`
}

// NetworkPolicy defines network isolation rules for sandboxes.
type NetworkPolicy struct {
	// DefaultDeny blocks all egress traffic by default.
	DefaultDeny bool `json:"default_deny" toml:"default_deny"`

	// AllowedEgressHosts is a list of hostnames/IPs that sandboxes can connect to.
	// Only applies when DefaultDeny is true.
	AllowedEgressHosts []string `json:"allowed_egress_hosts" toml:"allowed_egress_hosts"`

	// AllowedEgressPorts is a list of ports that sandboxes can connect to.
	AllowedEgressPorts []int `json:"allowed_egress_ports" toml:"allowed_egress_ports"`

	// AllowDNS permits DNS resolution (port 53 UDP/TCP).
	AllowDNS bool `json:"allow_dns" toml:"allow_dns"`

	// InternalOnly restricts traffic to Docker internal networks only.
	InternalOnly bool `json:"internal_only" toml:"internal_only"`
}

// FilesystemPolicy defines filesystem isolation rules.
type FilesystemPolicy struct {
	// ReadOnlyRoot makes the container root filesystem read-only.
	ReadOnlyRoot bool `json:"read_only_root" toml:"read_only_root"`

	// WritablePaths lists paths that are writable when ReadOnlyRoot is true.
	// Typically: /tmp, /workspace, /home
	WritablePaths []string `json:"writable_paths" toml:"writable_paths"`

	// TmpfsSize is the size of the tmpfs mount for /tmp (e.g., "64m").
	TmpfsSize string `json:"tmpfs_size" toml:"tmpfs_size"`

	// NoExecPaths lists paths where execution is prohibited.
	NoExecPaths []string `json:"no_exec_paths" toml:"no_exec_paths"`

	// MaxFileSize is the maximum size of a single file in bytes.
	MaxFileSize int64 `json:"max_file_size" toml:"max_file_size"`
}

// ProcessPolicy defines process-level isolation rules.
type ProcessPolicy struct {
	// MaxProcesses is the maximum number of processes (pids.max cgroup).
	MaxProcesses int `json:"max_processes" toml:"max_processes"`

	// MaxOpenFiles is the maximum number of open file descriptors (RLIMIT_NOFILE).
	MaxOpenFiles int `json:"max_open_files" toml:"max_open_files"`

	// NoNewPrivileges prevents processes from gaining additional privileges.
	NoNewPrivileges bool `json:"no_new_privileges" toml:"no_new_privileges"`

	// DropCapabilities lists Linux capabilities to drop from the container.
	DropCapabilities []string `json:"drop_capabilities" toml:"drop_capabilities"`

	// User is the UID:GID to run the container process as.
	// Empty means root (not recommended for production).
	User string `json:"user" toml:"user"`

	// OOMScoreAdj adjusts the OOM killer priority (-1000 to 1000).
	OOMScoreAdj int `json:"oom_score_adj" toml:"oom_score_adj"`

	// MaxWallTime is the absolute maximum time a sandbox can exist.
	MaxWallTime time.Duration `json:"max_wall_time" toml:"max_wall_time"`
}

// GVisorConfig controls gVisor (runsc) sandbox runtime integration.
type GVisorConfig struct {
	// Enabled activates gVisor as the OCI runtime for sandboxes.
	Enabled bool `json:"enabled" toml:"enabled"`

	// Platform is the gVisor platform to use (ptrace, kvm, systrap).
	// "systrap" is recommended for best performance.
	Platform string `json:"platform" toml:"platform"`

	// Network is the gVisor network stack (sandbox, host, none).
	Network string `json:"network" toml:"network"`

	// Debug enables gVisor debug logging.
	Debug bool `json:"debug" toml:"debug"`
}

// SeccompConfig controls seccomp profile application.
type SeccompConfig struct {
	// Profile is the seccomp profile to use.
	// "default" uses Docker's default seccomp profile.
	// "strict" uses a minimal syscall allowlist.
	// "custom" uses the profile at CustomProfilePath.
	Profile string `json:"profile" toml:"profile"`

	// CustomProfilePath is the path to a custom seccomp profile JSON file.
	CustomProfilePath string `json:"custom_profile_path,omitempty" toml:"custom_profile_path"`
}

// DefaultSecurityConfig returns the recommended security configuration
// for production deployments.
func DefaultSecurityConfig() SecurityConfig {
	return SecurityConfig{
		Network: NetworkPolicy{
			DefaultDeny:        true,
			AllowedEgressHosts: []string{},
			AllowedEgressPorts: []int{},
			AllowDNS:           false,
			InternalOnly:       true,
		},
		Filesystem: FilesystemPolicy{
			ReadOnlyRoot:  true,
			WritablePaths: []string{"/tmp", "/workspace", "/home"},
			TmpfsSize:     "64m",
			NoExecPaths:   []string{"/tmp"},
			MaxFileSize:   50 * 1024 * 1024, // 50 MB
		},
		Process: ProcessPolicy{
			MaxProcesses:    64,
			MaxOpenFiles:    1024,
			NoNewPrivileges: true,
			DropCapabilities: []string{
				"ALL",
			},
			User:        "1000:1000",
			OOMScoreAdj: 500,
			MaxWallTime: 2 * time.Hour,
		},
		GVisor: GVisorConfig{
			Enabled:  false,
			Platform: "systrap",
			Network:  "sandbox",
			Debug:    false,
		},
		Seccomp: SeccompConfig{
			Profile: "default",
		},
	}
}

// SecurityProfile returns the Docker security options for a sandbox config.
// This is used when creating the Docker container.
func SecurityProfile(cfg *SandboxConfig, sec SecurityConfig) []string {
	var opts []string

	if sec.Process.NoNewPrivileges {
		opts = append(opts, "no-new-privileges:true")
	}

	switch sec.Seccomp.Profile {
	case "strict":
		opts = append(opts, "seccomp=strict")
	case "custom":
		if sec.Seccomp.CustomProfilePath != "" {
			opts = append(opts, "seccomp="+sec.Seccomp.CustomProfilePath)
		}
	default:
		// Use Docker's default seccomp profile.
	}

	return opts
}

// NetworkMode returns the Docker network mode for a sandbox.
func NetworkMode(cfg *SandboxConfig, sec SecurityConfig) string {
	if !cfg.NetworkEnabled {
		return "none"
	}
	if sec.Network.InternalOnly {
		return "operator-sandbox-internal"
	}
	return "operator-sandbox"
}

// ContainerCapabilities returns the capabilities to add/drop for the container.
func ContainerCapabilities(sec SecurityConfig) (add []string, drop []string) {
	drop = sec.Process.DropCapabilities
	// No capabilities are added by default.
	return nil, drop
}

// RuntimeName returns the OCI runtime to use based on security config.
func RuntimeName(sec SecurityConfig) string {
	if sec.GVisor.Enabled {
		return "runsc"
	}
	return "runc"
}
