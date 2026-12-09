package gim_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/slime21023/gim"
)

func TestRequestNormalizeAndGetenv(t *testing.T) {
	t.Parallel()

	var req gim.Request
	if got := req.Getenv("MISSING"); got != "" {
		t.Fatalf("Getenv() = %q, want empty string", got)
	}

	norm := req.Normalize()
	data, err := io.ReadAll(norm.Stdin)
	if err != nil {
		t.Fatalf("reading normalized stdin: %v", err)
	}
	if len(data) != 0 {
		t.Fatalf("normalized stdin len = %d, want 0", len(data))
	}
	if _, err := io.WriteString(norm.Stdout, "ok"); err != nil {
		t.Fatalf("writing normalized stdout: %v", err)
	}
	if _, err := io.WriteString(norm.Stderr, "err"); err != nil {
		t.Fatalf("writing normalized stderr: %v", err)
	}

	envReq := gim.Request{Env: map[string]string{"APP_ENV": "prod"}}
	if got := envReq.Getenv("APP_ENV"); got != "prod" {
		t.Fatalf("Getenv(APP_ENV) = %q, want %q", got, "prod")
	}
}

func TestChainOrderAndNormalize(t *testing.T) {
	t.Parallel()

	var trace []string
	record := func(label string) gim.Middleware {
		return func(next gim.Handler) gim.Handler {
			return func(ctx context.Context, req gim.Request) int {
				trace = append(trace, "before:"+label)
				code := next(ctx, req)
				trace = append(trace, "after:"+label)
				return code
			}
		}
	}

	base := func(_ context.Context, req gim.Request) int {
		fmt.Fprintln(req.Stdout, "safe")
		trace = append(trace, "handler")
		return gim.ExitOK
	}

	h := gim.Chain(base, record("outer"), nil, record("inner"))
	if code := h(context.Background(), gim.Request{}); code != gim.ExitOK {
		t.Fatalf("code = %d, want %d", code, gim.ExitOK)
	}

	want := []string{
		"before:outer",
		"before:inner",
		"handler",
		"after:inner",
		"after:outer",
	}
	if !slices.Equal(trace, want) {
		t.Fatalf("trace = %v, want %v", trace, want)
	}
}

func TestHandleErrAndErrorf(t *testing.T) {
	t.Parallel()

	t.Run("nil error returns ExitOK", func(t *testing.T) {
		t.Parallel()

		h := gim.HandleErr(func(_ context.Context, req gim.Request) error {
			fmt.Fprintln(req.Stdout, "ok")
			return nil
		})
		if code := h(context.Background(), gim.Request{}); code != gim.ExitOK {
			t.Fatalf("code = %d, want %d", code, gim.ExitOK)
		}
	})

	t.Run("plain error returns ExitError", func(t *testing.T) {
		t.Parallel()

		var stderr bytes.Buffer
		h := gim.HandleErr(func(_ context.Context, _ gim.Request) error {
			return errors.New("boom")
		})
		code := h(context.Background(), gim.Request{Stderr: &stderr})
		if code != gim.ExitError {
			t.Fatalf("code = %d, want %d", code, gim.ExitError)
		}
		if stderr.String() != "boom\n" {
			t.Fatalf("stderr = %q, want %q", stderr.String(), "boom\n")
		}
	})

	t.Run("Errorf preserves ExitCoder and Unwrap", func(t *testing.T) {
		t.Parallel()

		sentinel := errors.New("bad arg")
		wrapped := gim.Errorf(gim.ExitUsage, "parse: %w", sentinel)
		if !errors.Is(wrapped, sentinel) {
			t.Fatal("errors.Is(wrapped, sentinel) = false, want true")
		}

		var stderr bytes.Buffer
		h := gim.HandleErr(func(_ context.Context, _ gim.Request) error {
			return wrapped
		})
		code := h(context.Background(), gim.Request{Stderr: &stderr})
		if code != gim.ExitUsage {
			t.Fatalf("code = %d, want %d", code, gim.ExitUsage)
		}
		if stderr.String() != "parse: bad arg\n" {
			t.Fatalf("stderr = %q, want %q", stderr.String(), "parse: bad arg\n")
		}
	})

	t.Run("Exit returns code silently without writing stderr", func(t *testing.T) {
		t.Parallel()

		var stderr bytes.Buffer
		h := gim.HandleErr(func(_ context.Context, _ gim.Request) error {
			return gim.Exit(gim.ExitUsage)
		})
		code := h(context.Background(), gim.Request{Stderr: &stderr})
		if code != gim.ExitUsage {
			t.Fatalf("code = %d, want %d", code, gim.ExitUsage)
		}
		if stderr.Len() != 0 {
			t.Fatalf("stderr = %q, want empty", stderr.String())
		}
	})
}

func TestWithRecovery(t *testing.T) {
	t.Parallel()

	t.Run("recovers string panic", func(t *testing.T) {
		t.Parallel()

		var stderr bytes.Buffer
		h := gim.Chain(func(_ context.Context, _ gim.Request) int {
			panic("boom")
		}, gim.WithRecovery())

		code := h(context.Background(), gim.Request{Stderr: &stderr})
		if code != gim.ExitError {
			t.Fatalf("code = %d, want %d", code, gim.ExitError)
		}
		if !strings.Contains(stderr.String(), "panic: boom") {
			t.Fatalf("stderr = %q, want panic message", stderr.String())
		}
	})

	t.Run("passes through normal exit code", func(t *testing.T) {
		t.Parallel()

		var stderr bytes.Buffer
		h := gim.Chain(func(_ context.Context, _ gim.Request) int {
			return gim.ExitUsage
		}, gim.WithRecovery())

		if code := h(context.Background(), gim.Request{Stderr: &stderr}); code != gim.ExitUsage {
			t.Fatalf("code = %d, want %d", code, gim.ExitUsage)
		}
		if stderr.Len() != 0 {
			t.Fatalf("stderr = %q, want empty", stderr.String())
		}
	})
}

func TestWithTiming(t *testing.T) {
	t.Parallel()

	t.Run("records elapsed duration", func(t *testing.T) {
		t.Parallel()

		var got time.Duration
		called := false
		h := gim.Chain(func(_ context.Context, _ gim.Request) int {
			time.Sleep(5 * time.Millisecond)
			return gim.ExitOK
		}, gim.WithTiming(func(d time.Duration) {
			called = true
			got = d
		}))

		if code := h(context.Background(), gim.Request{}); code != gim.ExitOK {
			t.Fatalf("code = %d, want %d", code, gim.ExitOK)
		}
		if !called || got <= 0 {
			t.Fatalf("called=%v duration=%v, want true and > 0", called, got)
		}
	})

	t.Run("nil callback is no-op", func(t *testing.T) {
		t.Parallel()

		h := gim.Chain(func(_ context.Context, _ gim.Request) int { return gim.ExitOK }, gim.WithTiming(nil))
		if code := h(context.Background(), gim.Request{}); code != gim.ExitOK {
			t.Fatalf("code = %d, want %d", code, gim.ExitOK)
		}
	})
}

func TestNewFlagSetAndParseFlags(t *testing.T) {
	t.Parallel()

	t.Run("parses valid flags", func(t *testing.T) {
		t.Parallel()

		var stderr bytes.Buffer
		req := gim.Request{Args: []string{"-name=gim", "-count=3"}, Stderr: &stderr}
		fs := gim.NewFlagSet("greet", req)
		name := fs.String("name", "", "target name")
		count := fs.Int("count", 1, "repeat count")

		code, ok := gim.ParseFlags(fs, req)
		if !ok || code != gim.ExitOK {
			t.Fatalf("ParseFlags() = (%d, %v), want (%d, true)", code, ok, gim.ExitOK)
		}
		if *name != "gim" || *count != 3 {
			t.Fatalf("got name=%q count=%d, want gim/3", *name, *count)
		}
	})

	t.Run("help flag writes to stdout and returns ExitOK", func(t *testing.T) {
		t.Parallel()

		var stdout, stderr bytes.Buffer
		req := gim.Request{Args: []string{"--help"}, Stdout: &stdout, Stderr: &stderr}
		fs := gim.NewFlagSet("greet", req)
		_ = fs.String("name", "", "target name")

		code, ok := gim.ParseFlags(fs, req)
		if ok || code != gim.ExitOK {
			t.Fatalf("ParseFlags(--help) = (%d, %v), want (%d, false)", code, ok, gim.ExitOK)
		}
		if !strings.Contains(stdout.String(), "Usage of greet:") {
			t.Fatalf("stdout = %q, want usage output", stdout.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("stderr = %q, want empty", stderr.String())
		}
	})

	t.Run("invalid flag writes to stderr and returns ExitUsage", func(t *testing.T) {
		t.Parallel()

		var stdout, stderr bytes.Buffer
		req := gim.Request{Args: []string{"-unknown"}, Stdout: &stdout, Stderr: &stderr}
		fs := gim.NewFlagSet("greet", req)

		code, ok := gim.ParseFlags(fs, req)
		if ok || code != gim.ExitUsage {
			t.Fatalf("ParseFlags(-unknown) = (%d, %v), want (%d, false)", code, ok, gim.ExitUsage)
		}
		if stdout.Len() != 0 {
			t.Fatalf("stdout = %q, want empty", stdout.String())
		}
		if !strings.Contains(stderr.String(), "flag provided but not defined") {
			t.Fatalf("stderr = %q, want undefined flag message", stderr.String())
		}
	})
}

func TestDecodeAndWriteJSON(t *testing.T) {
	t.Parallel()

	type payload struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}

	var buf bytes.Buffer
	in := payload{Name: "gim", Count: 42}
	if err := gim.WriteJSON(&buf, in); err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}

	var out payload
	if err := gim.DecodeJSON(&buf, &out); err != nil {
		t.Fatalf("DecodeJSON() error = %v", err)
	}
	if out != in {
		t.Fatalf("decoded = %+v, want %+v", out, in)
	}

	if err := gim.DecodeJSON(nil, &out); err == nil {
		t.Fatal("DecodeJSON(nil) = nil, want error")
	}
	if err := gim.WriteJSON(nil, in); err == nil {
		t.Fatal("WriteJSON(nil) = nil, want error")
	}
}

func TestFail(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	if code := gim.Fail(&stderr, gim.ExitError, "open %s", "cfg"); code != gim.ExitError {
		t.Fatalf("code = %d, want %d", code, gim.ExitError)
	}
	if stderr.String() != "open cfg\n" {
		t.Fatalf("stderr = %q, want trailing newline", stderr.String())
	}

	stderr.Reset()
	if code := gim.Fail(&stderr, gim.ExitUsage, "done\n"); code != gim.ExitUsage {
		t.Fatalf("code = %d, want %d", code, gim.ExitUsage)
	}
	if stderr.String() != "done\n" {
		t.Fatalf("stderr = %q, want single newline", stderr.String())
	}

	if code := gim.Fail(nil, gim.ExitError, "ignored"); code != gim.ExitError {
		t.Fatalf("Fail(nil) code = %d, want %d", code, gim.ExitError)
	}
}

func TestRouterDispatchHelpAndCommandPath(t *testing.T) {
	t.Parallel()

	roleRouter := gim.Router(
		gim.Command{
			Name:    "list",
			Summary: "List roles",
			Run: func(ctx context.Context, req gim.Request) int {
				fmt.Fprintf(req.Stdout, "path=%s args=%s", strings.Join(gim.CommandPath(ctx), "/"), strings.Join(req.Args, ","))
				return gim.ExitOK
			},
		},
	)

	userRouter := gim.Router(
		gim.Command{
			Name:    "create",
			Summary: "Create a new user",
			Run: func(_ context.Context, req gim.Request) int {
				fmt.Fprintf(req.Stdout, "created:%s", strings.Join(req.Args, ","))
				return gim.ExitOK
			},
		},
		gim.Command{Name: "role", Summary: "Manage user roles", Run: roleRouter},
	)

	root := gim.Router(
		gim.Command{Name: "ping", Summary: "Health check", Run: func(_ context.Context, req gim.Request) int {
			fmt.Fprint(req.Stdout, "pong")
			return gim.ExitOK
		}},
		gim.Command{Name: "user", Summary: "Manage users", Run: userRouter},
	)

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:       "empty args shows root help",
			args:       nil,
			wantCode:   gim.ExitOK,
			wantStdout: "Commands:\n  ping  Health check\n  user  Manage users\n",
		},
		{
			name:       "short help flag",
			args:       []string{"-h"},
			wantCode:   gim.ExitOK,
			wantStdout: "Commands:\n  ping  Health check\n  user  Manage users\n",
		},
		{
			name:       "help subcommand",
			args:       []string{"help"},
			wantCode:   gim.ExitOK,
			wantStdout: "Commands:\n  ping  Health check\n  user  Manage users\n",
		},
		{
			name:       "nested help includes Usage path",
			args:       []string{"help", "user"},
			wantCode:   gim.ExitOK,
			wantStdout: "Usage: user <command>\n\nCommands:\n  create  Create a new user\n  role    Manage user roles\n",
		},
		{
			name:       "3-level nested help includes full Usage path",
			args:       []string{"help", "user", "role"},
			wantCode:   gim.ExitOK,
			wantStdout: "Usage: user role <command>\n\nCommands:\n  list  List roles\n",
		},
		{
			name:       "3-level command receives CommandPath",
			args:       []string{"user", "role", "list", "--all"},
			wantCode:   gim.ExitOK,
			wantStdout: "path=user/role/list args=--all",
		},
		{
			name:       "unknown top-level command",
			args:       []string{"bogus"},
			wantCode:   gim.ExitUsage,
			wantStderr: "unknown command: bogus\n\nCommands:\n  ping  Health check\n  user  Manage users\n",
		},
		{
			name:       "unknown nested command includes Usage path",
			args:       []string{"user", "bogus"},
			wantCode:   gim.ExitUsage,
			wantStderr: "unknown command: bogus\n\nUsage: user <command>\n\nCommands:\n  create  Create a new user\n  role    Manage user roles\n",
		},
		{
			name:       "help for unknown command",
			args:       []string{"help", "bogus"},
			wantCode:   gim.ExitUsage,
			wantStderr: "unknown command: bogus\n\nCommands:\n  ping  Health check\n  user  Manage users\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer
			origArgs := slices.Clone(tc.args)
			req := gim.Request{Args: tc.args, Stdout: &stdout, Stderr: &stderr}

			got := root(context.Background(), req)
			if got != tc.wantCode {
				t.Errorf("exit code = %d, want %d", got, tc.wantCode)
			}
			if stdout.String() != tc.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), tc.wantStdout)
			}
			if stderr.String() != tc.wantStderr {
				t.Errorf("stderr = %q, want %q", stderr.String(), tc.wantStderr)
			}
			if !slices.Equal(req.Args, origArgs) {
				t.Errorf("req.Args mutated: got %v, want %v", req.Args, origArgs)
			}
		})
	}
}

func TestRouterHelpWithoutSummaryAndZeroRequest(t *testing.T) {
	t.Parallel()

	r := gim.Router(
		gim.Command{Name: "bare", Run: func(_ context.Context, req gim.Request) int {
			fmt.Fprintln(req.Stdout, "ok")
			return gim.ExitOK
		}},
		gim.Command{Name: "with-desc", Summary: "Has summary", Run: func(_ context.Context, _ gim.Request) int { return gim.ExitOK }},
	)

	if code := r(context.Background(), gim.Request{Args: []string{"bare"}}); code != gim.ExitOK {
		t.Fatalf("code = %d, want %d", code, gim.ExitOK)
	}

	var stdout bytes.Buffer
	if code := r(context.Background(), gim.Request{Stdout: &stdout}); code != gim.ExitOK {
		t.Fatalf("code = %d, want %d", code, gim.ExitOK)
	}
	want := "Commands:\n  bare\n  with-desc  Has summary\n"
	if stdout.String() != want {
		t.Fatalf("stdout = %q, want %q", stdout.String(), want)
	}
}

func demoCLI() gim.Handler {
	return gim.Chain(
		gim.Router(
			gim.Command{
				Name:    "echo-json",
				Summary: "Echo JSON input with an env tag",
				Run: gim.HandleErr(func(_ context.Context, req gim.Request) error {
					var in map[string]string
					if err := gim.DecodeJSON(req.Stdin, &in); err != nil {
						return fmt.Errorf("decode: %w", err)
					}
					in["env"] = req.Getenv("GIM_TAG")
					return gim.WriteJSON(req.Stdout, in)
				}),
			},
			gim.Command{
				Name:    "fail",
				Summary: "Exit with a custom code",
				Run: gim.HandleErr(func(_ context.Context, _ gim.Request) error {
					return gim.Errorf(gim.ExitUsage, "bad input")
				}),
			},
		),
		gim.WithRecovery(),
	)
}

// TestHelperProcess is invoked as a subprocess by TestCLIContractSymmetry to
// exercise Run and Exec end-to-end without requiring a separate binary build.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GIM_HELPER_PROCESS") != "1" {
		return
	}

	idx := slices.Index(os.Args, "--")
	if idx == -1 {
		os.Exit(gim.ExitUsage)
	}
	os.Args = append([]string{os.Args[0]}, os.Args[idx+1:]...)
	os.Exit(gim.Run(context.Background(), demoCLI()))
}

func TestCLIContractSymmetry(t *testing.T) {
	t.Parallel()

	t.Run("in-memory", func(t *testing.T) {
		t.Parallel()
		verifyCLIContract(t, demoCLI())
	})

	t.Run("subprocess-exec", func(t *testing.T) {
		t.Parallel()

		bin, err := os.Executable()
		if err != nil {
			t.Fatalf("os.Executable() error = %v", err)
		}

		subproc := func(ctx context.Context, req gim.Request) int {
			sub := req
			sub.Args = append([]string{"-test.run=^TestHelperProcess$", "--"}, req.Args...)
			env := currentEnv()
			maps.Copy(env, req.Env)
			env["GIM_HELPER_PROCESS"] = "1"
			sub.Env = env
			return gim.Exec(bin)(ctx, sub)
		}

		verifyCLIContract(t, subproc)
	})
}

func verifyCLIContract(t *testing.T, h gim.Handler) {
	t.Helper()

	t.Run("json pipe with env", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := h(context.Background(), gim.Request{
			Args:   []string{"echo-json"},
			Env:    map[string]string{"GIM_TAG": "v1=prod"},
			Stdin:  strings.NewReader(`{"msg":"hello"}`),
			Stdout: &stdout,
			Stderr: &stderr,
		})
		if code != gim.ExitOK {
			t.Fatalf("code = %d, want %d (stderr=%q)", code, gim.ExitOK, stderr.String())
		}

		var out map[string]string
		if err := gim.DecodeJSON(&stdout, &out); err != nil {
			t.Fatalf("DecodeJSON() error = %v", err)
		}
		if out["msg"] != "hello" || out["env"] != "v1=prod" {
			t.Fatalf("out = %v, want msg=hello env=v1=prod", out)
		}
	})

	t.Run("error exit code and stderr", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := h(context.Background(), gim.Request{
			Args:   []string{"fail"},
			Stdout: &stdout,
			Stderr: &stderr,
		})
		if code != gim.ExitUsage {
			t.Fatalf("code = %d, want %d", code, gim.ExitUsage)
		}
		if strings.TrimSpace(stderr.String()) != "bad input" {
			t.Fatalf("stderr = %q, want %q", stderr.String(), "bad input")
		}
	})

	t.Run("help output", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := h(context.Background(), gim.Request{
			Args:   []string{"--help"},
			Stdout: &stdout,
			Stderr: &stderr,
		})
		if code != gim.ExitOK {
			t.Fatalf("code = %d, want %d", code, gim.ExitOK)
		}
		if !strings.Contains(stdout.String(), "echo-json") {
			t.Fatalf("stdout = %q, want command listing", stdout.String())
		}
	})
}

func TestExecMissingBinary(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	code := gim.Exec("nonexistent-gim-binary-xyz")(context.Background(), gim.Request{Stderr: &stderr})
	if code != gim.ExitError {
		t.Fatalf("code = %d, want %d", code, gim.ExitError)
	}
	if !strings.Contains(stderr.String(), "exec nonexistent-gim-binary-xyz") {
		t.Fatalf("stderr = %q, want exec error message", stderr.String())
	}
}

func currentEnv() map[string]string {
	env := make(map[string]string)
	for _, entry := range os.Environ() {
		if k, v, ok := strings.Cut(entry, "="); ok {
			env[k] = v
		}
	}
	return env
}
