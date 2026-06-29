package task

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

type scriptTask struct {
	command    string
	args       []string
	workingDir string
	env        map[string]string
}

func NewScriptTask(config map[string]any) (Handler, error) {
	command, _ := config["command"].(string)
	if command == "" {
		return nil, fmt.Errorf("script task requires 'command' in config")
	}

	var args []string
	if raw, ok := config["args"].([]any); ok {
		for _, a := range raw {
			args = append(args, fmt.Sprintf("%v", a))
		}
	}

	workingDir, _ := config["working_dir"].(string)

	env := make(map[string]string)
	if e, ok := config["env"].(map[string]any); ok {
		for k, v := range e {
			env[k] = fmt.Sprintf("%v", v)
		}
	}

	return &scriptTask{command: command, args: args, workingDir: workingDir, env: env}, nil
}

func (t *scriptTask) Execute(ctx TaskContext) TaskResult {
	parts := strings.Fields(t.command)
	if len(t.args) > 0 {
		parts = append(parts, t.args...)
	}

	cmd := exec.CommandContext(ctx.Ctx, parts[0], parts[1:]...)

	if t.workingDir != "" {
		cmd.Dir = t.workingDir
	}

	// Inherit host env and layer task-specific overrides
	cmd.Env = os.Environ()
	for k, v := range t.env {
		// Resolve secret template references
		resolved := resolveSecretRef(ctx, v)
		cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", k, resolved))
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Start()
	if err != nil {
		return TaskResult{Error: fmt.Errorf("failed to start script: %w", err)}
	}

	// Wait in a goroutine so we can detect context cancellation and do two-phase stop
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		exitCode := 0
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				exitCode = exitErr.ExitCode()
			} else {
				return TaskResult{Error: fmt.Errorf("script execution error: %w", err)}
			}
		}
		output := map[string]any{
			"stdout":    stdout.String(),
			"stderr":    stderr.String(),
			"exit_code": exitCode,
		}
		if exitCode != 0 {
			return TaskResult{Output: output, Error: fmt.Errorf("script exited with code %d", exitCode)}
		}
		return TaskResult{Output: output}

	case <-ctx.Ctx.Done():
		// Phase 1: graceful SIGTERM
		twoPhaseStop(cmd, done)
		return TaskResult{Error: ctx.Ctx.Err()}
	}
}

func twoPhaseStop(cmd *exec.Cmd, done chan error) {
	if cmd.Process == nil {
		return
	}
	cmd.Process.Signal(os.Interrupt)
	select {
	case <-done:
		return
	case <-time.After(5 * time.Second):
		// Phase 2: force kill
		cmd.Process.Kill()
		<-done
	}
}

// resolveSecretRef replaces {{ secret "key" }} templates with the actual secret value.
func resolveSecretRef(ctx TaskContext, value string) string {
	if !strings.Contains(value, "secret") {
		return value
	}
	// Simple extraction: {{ secret "outputs.task.key" }}
	prefix := `{{ secret "`
	suffix := `" }}`
	start := strings.Index(value, prefix)
	if start == -1 {
		return value
	}
	keyStart := start + len(prefix)
	end := strings.Index(value[keyStart:], suffix)
	if end == -1 {
		return value
	}
	key := value[keyStart : keyStart+end]
	if raw, ok := ctx.State.GetSecret(key); ok {
		return raw
	}
	return value
}

