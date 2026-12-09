package gim

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
)

// Run executes h against the current OS process arguments, environment, and
// standard I/O streams, returning the resulting exit code.
func Run(ctx context.Context, h Handler) int {
	var args []string
	if len(os.Args) > 1 {
		args = os.Args[1:]
	}
	req := Request{
		Args:   args,
		Env:    parseEnviron(os.Environ()),
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}
	return h(ctx, req)
}

// Main runs h with a context canceled on SIGINT or SIGTERM, then exits the
// process with the returned exit code.
func Main(h Handler) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := Run(ctx, h)
	stop()
	os.Exit(code)
}

// Exec returns a Handler that executes the external binary bin as a subprocess,
// forwarding ctx, Args, Env, and stdio streams and returning its POSIX exit
// code. This enables running the same contract test suite against both
// in-memory Handlers and compiled binaries.
func Exec(bin string) Handler {
	return func(ctx context.Context, req Request) int {
		req = req.Normalize()
		//nolint:gosec // G204: Exec intentionally launches the caller-specified binary.
		cmd := exec.CommandContext(ctx, bin, req.Args...)
		cmd.Stdin = req.Stdin
		cmd.Stdout = req.Stdout
		cmd.Stderr = req.Stderr
		if req.Env != nil {
			cmd.Env = formatEnviron(req.Env)
		}

		err := cmd.Run()
		if err == nil {
			return ExitOK
		}

		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			return exitErr.ExitCode()
		}
		return Fail(req.Stderr, ExitError, "exec %s: %v", bin, err)
	}
}

func parseEnviron(environ []string) map[string]string {
	env := make(map[string]string, len(environ))
	for _, entry := range environ {
		k, v, ok := strings.Cut(entry, "=")
		if ok {
			env[k] = v
		}
	}
	return env
}

func formatEnviron(env map[string]string) []string {
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}
