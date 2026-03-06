// Copyright 2026 Operator Online.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0

package operator

// Language represents a supported programming language runtime.
type Language string

const (
	// LangPython is the Python 3.12 runtime.
	LangPython Language = "python"

	// LangNode is the Node.js 22 LTS runtime.
	LangNode Language = "node"

	// LangGo is the Go 1.22 runtime.
	LangGo Language = "go"

	// LangRust is the Rust (latest stable) runtime.
	LangRust Language = "rust"

	// LangJava is the Java 21 LTS runtime.
	LangJava Language = "java"
)

// Runtime defines a language runtime with its container image,
// execution command, and package manager.
type Runtime struct {
	// Language is the language identifier.
	Language Language

	// DisplayName is the human-readable name.
	DisplayName string

	// Image is the Docker image for this runtime.
	// Uses minimal Alpine-based images where possible.
	Image string

	// ExecCommand is the command used to execute source files.
	ExecCommand string

	// REPLCommand is the command to start an interactive REPL.
	REPLCommand string

	// PackageManager is the command prefix for installing packages.
	// Empty string means the runtime has no package manager.
	PackageManager string

	// Extension is the file extension for source files (including dot).
	Extension string

	// EntryPoint is the container entrypoint command.
	EntryPoint string

	// BaseSize is the approximate compressed image size in MB.
	BaseSize int

	// Tier is the minimum tier required for this runtime.
	MinTier string
}

// runtimes is the registry of all supported language runtimes.
var runtimes = map[Language]*Runtime{
	LangPython: {
		Language:       LangPython,
		DisplayName:    "Python 3.12",
		Image:          "operatoronline/sandbox-python:3.12-alpine",
		ExecCommand:    "python3",
		REPLCommand:    "python3 -i",
		PackageManager: "pip install --quiet",
		Extension:      ".py",
		EntryPoint:     "/usr/local/bin/execd",
		BaseSize:       45,
		MinTier:        "free",
	},
	LangNode: {
		Language:       LangNode,
		DisplayName:    "Node.js 22 LTS",
		Image:          "operatoronline/sandbox-node:22-alpine",
		ExecCommand:    "node",
		REPLCommand:    "node -i",
		PackageManager: "npm install --silent",
		Extension:      ".js",
		EntryPoint:     "/usr/local/bin/execd",
		BaseSize:       50,
		MinTier:        "free",
	},
	LangGo: {
		Language:       LangGo,
		DisplayName:    "Go 1.22",
		Image:          "operatoronline/sandbox-go:1.22-alpine",
		ExecCommand:    "go run",
		REPLCommand:    "",
		PackageManager: "go get",
		Extension:      ".go",
		EntryPoint:     "/usr/local/bin/execd",
		BaseSize:       120,
		MinTier:        "standard",
	},
	LangRust: {
		Language:       LangRust,
		DisplayName:    "Rust (stable)",
		Image:          "operatoronline/sandbox-rust:stable-alpine",
		ExecCommand:    "rustc -o /tmp/out && /tmp/out",
		REPLCommand:    "",
		PackageManager: "cargo add",
		Extension:      ".rs",
		EntryPoint:     "/usr/local/bin/execd",
		BaseSize:       150,
		MinTier:        "standard",
	},
	LangJava: {
		Language:       LangJava,
		DisplayName:    "Java 21 LTS",
		Image:          "operatoronline/sandbox-java:21-alpine",
		ExecCommand:    "java",
		REPLCommand:    "jshell",
		PackageManager: "",
		Extension:      ".java",
		EntryPoint:     "/usr/local/bin/execd",
		BaseSize:       180,
		MinTier:        "pro",
	},
}

// GetRuntime returns the runtime definition for a language.
// Returns false if the language is not supported.
func GetRuntime(lang Language) (*Runtime, bool) {
	rt, ok := runtimes[lang]
	return rt, ok
}

// ListRuntimes returns all registered runtime definitions.
func ListRuntimes() []*Runtime {
	result := make([]*Runtime, 0, len(runtimes))
	for _, rt := range runtimes {
		result = append(result, rt)
	}
	return result
}

// SupportedLanguages returns all supported language identifiers.
func SupportedLanguages() []Language {
	langs := make([]Language, 0, len(runtimes))
	for lang := range runtimes {
		langs = append(langs, lang)
	}
	return langs
}

// RegisterRuntime registers a custom language runtime.
// This can be used to add support for additional languages.
func RegisterRuntime(rt *Runtime) {
	runtimes[rt.Language] = rt
}
