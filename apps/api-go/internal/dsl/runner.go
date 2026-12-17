// ============================================================
// File      : runner.go
// Proyek    : ContentHub (apps/api-go/internal/dsl)
// Deskripsi : Deep module eksekusi binary packages/dsl-rust (contenthub-dsl-cli) secara aman
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

package dsl

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/contenthub/monorepo/apps/api-go/internal/library"
)

const cliValidationFailedExitCode = 3

type Report struct {
	RulesetID          string                    `json:"ruleset_id"`
	RulesetVersion     string                    `json:"ruleset_version"`
	Score              int                       `json:"score"`
	Passed             bool                      `json:"passed"`
	HardFailureCount   int                       `json:"hard_failure_count"`
	GuidelineCount     int                       `json:"guideline_count"`
	EvaluatedRuleCount int                       `json:"evaluated_rule_count"`
	ParseDiagnostics   []library.ParseDiagnostic `json:"parse_diagnostics"`
	Issues             []library.ValidationIssue `json:"issues"`
}

type Runner struct {
	cliBinaryPath string
	rulesDir      string
	timeout       time.Duration
}

// NewRunnerFromEnv menyelesaikan lokasi binary contenthub-dsl-cli dan direktori contracts/dsl-rules.
func NewRunnerFromEnv() (*Runner, error) {
	cliPath := resolveWorkspacePath(
		os.Getenv("DSL_CLI_BIN"),
		"packages/dsl-rust/target/release/contenthub-dsl-cli",
		"/app/bin/contenthub-dsl-cli",
	)
	if cliPath == "" {
		return nil, errors.New("dsl.NewRunnerFromEnv: contenthub-dsl-cli binary not found (set DSL_CLI_BIN)")
	}

	rulesDir := resolveWorkspacePath(
		os.Getenv("DSL_RULES_DIR"),
		"contracts/dsl-rules",
		"/app/contracts/dsl-rules",
	)
	if rulesDir == "" {
		return nil, errors.New("dsl.NewRunnerFromEnv: contracts/dsl-rules directory not found (set DSL_RULES_DIR)")
	}

	absCLI, err := filepath.Abs(cliPath)
	if err != nil {
		return nil, fmt.Errorf("dsl.NewRunnerFromEnv.absCLI: %w", err)
	}
	absRules, err := filepath.Abs(rulesDir)
	if err != nil {
		return nil, fmt.Errorf("dsl.NewRunnerFromEnv.absRules: %w", err)
	}

	return &Runner{
		cliBinaryPath: absCLI,
		rulesDir:      absRules,
		timeout:       10 * time.Second,
	}, nil
}

// ValidateScript memanggil binary Rust contenthub-dsl-cli tanpa shell untuk mengevaluasi naskah DSL.
func (r *Runner) ValidateScript(
	ctx context.Context,
	scriptDSL string,
	contentType string,
	defaultPlatform string,
) (Report, error) {
	validPlatform, err := library.ValidatePlatform(defaultPlatform)
	if err != nil {
		return Report{}, fmt.Errorf("dsl.ValidateScript: %w", err)
	}

	tmpFile, err := os.CreateTemp("", "contenthub-dsl-*.md")
	if err != nil {
		return Report{}, fmt.Errorf("dsl.ValidateScript.CreateTemp: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = os.Remove(tmpPath)
	}()

	if _, err := tmpFile.WriteString(scriptDSL); err != nil {
		_ = tmpFile.Close()
		return Report{}, fmt.Errorf("dsl.ValidateScript.WriteTemp: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return Report{}, fmt.Errorf("dsl.ValidateScript.CloseTemp: %w", err)
	}

	hookRulesPath := filepath.Join(r.rulesDir, "hook-stack.rules.json")
	eduRulesPath := filepath.Join(r.rulesDir, "education.rules.json")
	safeZoneRulesPath := filepath.Join(r.rulesDir, "safe-zone.rules.json")

	args := []string{"validate", tmpPath, hookRulesPath}
	if contentType == "education" {
		args = append(args, eduRulesPath)
	}
	args = append(args, "--safe-zone", safeZoneRulesPath, "--platform", validPlatform)

	execCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	cmd := exec.CommandContext(execCtx, r.cliBinaryPath, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	if runErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(runErr, &exitErr) || exitErr.ExitCode() != cliValidationFailedExitCode {
			return Report{}, fmt.Errorf("dsl.ValidateScript.Exec: %w (stderr: %s)", runErr, stderr.String())
		}
	}

	var report Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		return Report{}, fmt.Errorf("dsl.ValidateScript.DecodeJSON: %w", err)
	}
	if report.Issues == nil {
		report.Issues = []library.ValidationIssue{}
	}
	return report, nil
}

func resolveWorkspacePath(envOverride string, relTarget string, containerFallback string) string {
	if envOverride != "" {
		if _, err := os.Stat(envOverride); err == nil {
			return envOverride
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		dir := cwd
		for depth := 0; depth < 6; depth++ {
			candidate := filepath.Join(dir, relTarget)
			if _, err := os.Stat(candidate); err == nil {
				return candidate
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if _, err := os.Stat(containerFallback); err == nil {
		return containerFallback
	}
	return ""
}
