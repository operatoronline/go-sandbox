// Copyright 2026 Operator Online.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0

package operator

import (
	"fmt"
	"time"
)

// Config is the top-level configuration for Operator Sandbox.
type Config struct {
	// Server configures the API server.
	Server ServerConfig `json:"server" toml:"server"`

	// Pool configures sandbox pooling behavior.
	Pool PoolConfig `json:"pool" toml:"pool"`

	// Security configures default isolation policies.
	Security SecurityConfig `json:"security" toml:"security"`

	// Tiers defines resource limit tiers for different use cases.
	Tiers map[string]TierConfig `json:"tiers" toml:"tiers"`

	// Docker configures the Docker runtime.
	Docker DockerConfig `json:"docker" toml:"docker"`
}

// ServerConfig configures the Operator Sandbox API server.
type ServerConfig struct {
	// Host is the address to listen on.
	Host string `json:"host" toml:"host"`

	// Port is the port to listen on.
	Port int `json:"port" toml:"port"`

	// APIKey is an optional key for authenticating API requests.
	APIKey string `json:"api_key,omitempty" toml:"api_key"`

	// LogLevel controls logging verbosity (debug, info, warn, error).
	LogLevel string `json:"log_level" toml:"log_level"`
}

// PoolConfig configures sandbox pool behavior.
type PoolConfig struct {
	// MaxTotal is the maximum number of concurrent sandboxes across all languages.
	MaxTotal int `json:"max_total" toml:"max_total"`

	// Languages lists the languages to pre-warm sandboxes for.
	Languages []Language `json:"languages" toml:"languages"`

	// PerLanguage contains per-language pool settings.
	PerLanguage map[Language]LanguagePoolConfig `json:"per_language" toml:"per_language"`

	// PreWarmInterval is how often the pool checks for pre-warming needs.
	PreWarmInterval time.Duration `json:"pre_warm_interval" toml:"pre_warm_interval"`
}

// LanguagePoolConfig configures pool behavior for a specific language.
type LanguagePoolConfig struct {
	// MinReady is the minimum number of pre-warmed sandboxes to maintain.
	MinReady int `json:"min_ready" toml:"min_ready"`

	// MaxReady is the maximum number of pre-warmed sandboxes.
	MaxReady int `json:"max_ready" toml:"max_ready"`

	// MaxIdleTTL is how long a pre-warmed sandbox can sit idle before reaping.
	MaxIdleTTL time.Duration `json:"max_idle_ttl" toml:"max_idle_ttl"`
}

// LanguageConfig returns the pool configuration for a specific language,
// falling back to sensible defaults if not explicitly configured.
func (pc *PoolConfig) LanguageConfig(lang Language) LanguagePoolConfig {
	if cfg, ok := pc.PerLanguage[lang]; ok {
		return cfg
	}
	return LanguagePoolConfig{
		MinReady:   1,
		MaxReady:   3,
		MaxIdleTTL: 10 * time.Minute,
	}
}

// TierConfig defines resource limits for a usage tier.
// Agents are assigned a tier that determines their sandbox constraints.
type TierConfig struct {
	// Name is the human-readable tier name.
	Name string `json:"name" toml:"name"`

	// MemoryLimit is the max memory in bytes for sandboxes in this tier.
	MemoryLimit int64 `json:"memory_limit" toml:"memory_limit"`

	// CPULimit is the max CPU in millicores for sandboxes in this tier.
	CPULimit int `json:"cpu_limit" toml:"cpu_limit"`

	// DiskLimit is the max disk usage in bytes for sandboxes in this tier.
	DiskLimit int64 `json:"disk_limit" toml:"disk_limit"`

	// ExecTimeout is the max execution time for a single command.
	ExecTimeout time.Duration `json:"exec_timeout" toml:"exec_timeout"`

	// SandboxTTL is the max lifetime of a sandbox.
	SandboxTTL time.Duration `json:"sandbox_ttl" toml:"sandbox_ttl"`

	// MaxConcurrent is the max concurrent sandboxes for this tier.
	MaxConcurrent int `json:"max_concurrent" toml:"max_concurrent"`

	// Languages lists the runtimes available in this tier.
	Languages []Language `json:"languages" toml:"languages"`

	// NetworkEnabled indicates whether sandboxes in this tier have network access.
	NetworkEnabled bool `json:"network_enabled" toml:"network_enabled"`
}

// DockerConfig configures the Docker runtime.
type DockerConfig struct {
	// Host is the Docker daemon socket (default: unix:///var/run/docker.sock).
	Host string `json:"host" toml:"host"`

	// Network is the Docker network to attach sandboxes to.
	Network string `json:"network" toml:"network"`

	// Runtime is the OCI runtime to use (runc, runsc for gVisor).
	Runtime string `json:"runtime" toml:"runtime"`

	// RegistryPrefix is the prefix for pulling sandbox images.
	RegistryPrefix string `json:"registry_prefix" toml:"registry_prefix"`
}

// SandboxConfig holds the resolved configuration for a single sandbox instance.
type SandboxConfig struct {
	// MemoryLimit in bytes.
	MemoryLimit int64

	// CPULimit in millicores.
	CPULimit int

	// DiskLimit in bytes.
	DiskLimit int64

	// ExecTimeout for individual command executions.
	ExecTimeout time.Duration

	// SandboxTTL maximum lifetime of the sandbox.
	SandboxTTL time.Duration

	// NetworkEnabled controls network access.
	NetworkEnabled bool

	// WorkDir is the working directory inside the sandbox.
	WorkDir string

	// Env is additional environment variables to set.
	Env map[string]string
}

// SandboxConfigFor returns the resolved sandbox configuration for a language,
// using the default tier settings.
func (c *Config) SandboxConfigFor(lang Language) *SandboxConfig {
	tier := c.defaultTier()
	return &SandboxConfig{
		MemoryLimit:    tier.MemoryLimit,
		CPULimit:       tier.CPULimit,
		DiskLimit:      tier.DiskLimit,
		ExecTimeout:    tier.ExecTimeout,
		SandboxTTL:     tier.SandboxTTL,
		NetworkEnabled: tier.NetworkEnabled,
		WorkDir:        "/workspace",
		Env:            make(map[string]string),
	}
}

// defaultTier returns the "standard" tier, or the first defined tier.
func (c *Config) defaultTier() TierConfig {
	if tier, ok := c.Tiers["standard"]; ok {
		return tier
	}
	for _, tier := range c.Tiers {
		return tier
	}
	// Fallback.
	return TierConfig{
		Name:           "default",
		MemoryLimit:    256 * 1024 * 1024, // 256 MB
		CPULimit:       1000,              // 1 core
		DiskLimit:      512 * 1024 * 1024, // 512 MB
		ExecTimeout:    30 * time.Second,
		SandboxTTL:     10 * time.Minute,
		MaxConcurrent:  5,
		Languages:      []Language{LangPython, LangNode},
		NetworkEnabled: false,
	}
}

// Validate checks the configuration for errors.
func (c *Config) Validate() error {
	if c.Pool.MaxTotal <= 0 {
		return fmt.Errorf("pool.max_total must be positive")
	}
	if c.Server.Port <= 0 || c.Server.Port > 65535 {
		return fmt.Errorf("server.port must be between 1 and 65535")
	}
	return nil
}

// DefaultConfig returns a sensible default configuration for local development.
func DefaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			Host:     "127.0.0.1",
			Port:     8080,
			LogLevel: "info",
		},
		Pool: PoolConfig{
			MaxTotal:        20,
			Languages:       []Language{LangPython, LangNode},
			PreWarmInterval: 10 * time.Second,
			PerLanguage: map[Language]LanguagePoolConfig{
				LangPython: {
					MinReady:   2,
					MaxReady:   5,
					MaxIdleTTL: 10 * time.Minute,
				},
				LangNode: {
					MinReady:   1,
					MaxReady:   3,
					MaxIdleTTL: 10 * time.Minute,
				},
			},
		},
		Security: DefaultSecurityConfig(),
		Tiers: map[string]TierConfig{
			"free": {
				Name:           "free",
				MemoryLimit:    128 * 1024 * 1024, // 128 MB
				CPULimit:       500,                // 0.5 cores
				DiskLimit:      256 * 1024 * 1024,  // 256 MB
				ExecTimeout:    15 * time.Second,
				SandboxTTL:     5 * time.Minute,
				MaxConcurrent:  2,
				Languages:      []Language{LangPython, LangNode},
				NetworkEnabled: false,
			},
			"standard": {
				Name:           "standard",
				MemoryLimit:    512 * 1024 * 1024,  // 512 MB
				CPULimit:       1000,                // 1 core
				DiskLimit:      1024 * 1024 * 1024,  // 1 GB
				ExecTimeout:    60 * time.Second,
				SandboxTTL:     30 * time.Minute,
				MaxConcurrent:  5,
				Languages:      []Language{LangPython, LangNode, LangGo, LangRust},
				NetworkEnabled: false,
			},
			"pro": {
				Name:           "pro",
				MemoryLimit:    2048 * 1024 * 1024, // 2 GB
				CPULimit:       4000,                // 4 cores
				DiskLimit:      4096 * 1024 * 1024,  // 4 GB
				ExecTimeout:    300 * time.Second,
				SandboxTTL:     2 * time.Hour,
				MaxConcurrent:  10,
				Languages:      []Language{LangPython, LangNode, LangGo, LangRust, LangJava},
				NetworkEnabled: true,
			},
		},
		Docker: DockerConfig{
			Host:           "unix:///var/run/docker.sock",
			Network:        "operator-sandbox",
			Runtime:        "runc",
			RegistryPrefix: "operatoronline",
		},
	}
}
