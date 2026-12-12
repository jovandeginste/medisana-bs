//go:build tools

// Package tools tracks the build-time tools used by this project.
package tools

import (
	_ "github.com/a-h/templ/cmd/templ"
	_ "github.com/golangci/golangci-lint/v2/cmd/golangci-lint"
)
