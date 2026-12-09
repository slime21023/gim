//go:build integration

package integration_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/slime21023/gim"
)

var sampleBin string

func TestMain(m *testing.M) {
	tmpDir, err := os.MkdirTemp("", "gim-integration-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create temp dir: %v\n", err)
		os.Exit(1)
	}

	binName := "samplecli"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	sampleBin = filepath.Join(tmpDir, binName)

	cmd := exec.CommandContext(context.Background(), "go", "build", "-o", sampleBin, "./testdata/samplecli")
	if out, buildErr := cmd.CombinedOutput(); buildErr != nil {
		fmt.Fprintf(os.Stderr, "build samplecli: %v\n%s\n", buildErr, out)
		_ = os.RemoveAll(tmpDir)
		os.Exit(1)
	}

	code := m.Run()
	_ = os.RemoveAll(tmpDir)
	os.Exit(code)
}

func TestMainBinaryRoutingAndFlags(t *testing.T) {
	t.Parallel()

	cli := gim.Exec(sampleBin)

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:       "3-level subcommand default text format",
			args:       []string{"user", "role", "list"},
			wantCode:   gim.ExitOK,
			wantStdout: "admin,viewer\n",
		},
		{
			name:       "3-level subcommand json format",
			args:       []string{"user", "role", "list", "-format=json"},
			wantCode:   gim.ExitOK,
			wantStdout: "[\"admin\",\"viewer\"]\n",
		},
		{
			name:       "recursive help for 3-level router",
			args:       []string{"help", "user", "role"},
			wantCode:   gim.ExitOK,
			wantStdout: "Usage: user role <command>\n\nCommands:\n  list  List assigned roles\n",
		},
		{
			name:       "leaf flag help returns ExitOK on stdout with full command path",
			args:       []string{"user", "role", "list", "--help"},
			wantCode:   gim.ExitOK,
			wantStdout: "Usage of user role list:",
		},
		{
			name:       "invalid flag returns ExitUsage on stderr",
			args:       []string{"user", "role", "list", "-badflag"},
			wantCode:   gim.ExitUsage,
			wantStderr: "flag provided but not defined: -badflag",
		},
		{
			name:       "unsupported format returns ExitUsage",
			args:       []string{"user", "role", "list", "-format=xml"},
			wantCode:   gim.ExitUsage,
			wantStderr: "unsupported format: xml",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer
			code := cli(context.Background(), gim.Request{
				Args:   tc.args,
				Stdout: &stdout,
				Stderr: &stderr,
			})

			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d (stderr=%q)", code, tc.wantCode, stderr.String())
			}
			if tc.wantStdout != "" && !strings.Contains(stdout.String(), tc.wantStdout) {
				t.Errorf("stdout = %q, want substring %q", stdout.String(), tc.wantStdout)
			}
			if tc.wantStderr != "" && !strings.Contains(stderr.String(), tc.wantStderr) {
				t.Errorf("stderr = %q, want substring %q", stderr.String(), tc.wantStderr)
			}
		})
	}
}

func TestStreamingLiveAndHighVolume(t *testing.T) {
	t.Parallel()

	cli := gim.Exec(sampleBin)

	t.Run("live line-by-line streaming before stdin closes", func(t *testing.T) {
		t.Parallel()

		inR, inW := io.Pipe()
		outR, outW := io.Pipe()
		var stderr bytes.Buffer

		done := make(chan int, 1)
		go func() {
			defer outW.Close()
			done <- cli(context.Background(), gim.Request{
				Args:   []string{"filter"},
				Stdin:  inR,
				Stdout: outW,
				Stderr: &stderr,
			})
		}()

		reader := bufio.NewReader(outR)

		// Write first line without closing stdin and verify immediate output.
		if _, err := io.WriteString(inW, "{\"text\":\"first\"}\n"); err != nil {
			t.Fatalf("write first line: %v", err)
		}
		line1, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read first line: %v", err)
		}
		if line1 != "{\"text\":\"FIRST\"}\n" {
			t.Fatalf("line1 = %q, want %q", line1, "{\"text\":\"FIRST\"}\n")
		}

		// Write second line, close stdin, and verify clean EOF + exit code.
		if _, writeErr := io.WriteString(inW, "{\"text\":\"second\"}\n"); writeErr != nil {
			t.Fatalf("write second line: %v", writeErr)
		}
		if closeErr := inW.Close(); closeErr != nil {
			t.Fatalf("close stdin: %v", closeErr)
		}

		line2, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read second line: %v", err)
		}
		if line2 != "{\"text\":\"SECOND\"}\n" {
			t.Fatalf("line2 = %q, want %q", line2, "{\"text\":\"SECOND\"}\n")
		}

		if code := <-done; code != gim.ExitOK {
			t.Fatalf("exit code = %d, want %d (stderr=%q)", code, gim.ExitOK, stderr.String())
		}
	})

	t.Run("high-volume ndjson pipe without deadlock", func(t *testing.T) {
		t.Parallel()

		const total = 5000
		inR, inW := io.Pipe()
		outR, outW := io.Pipe()
		var stderr bytes.Buffer

		go func() {
			defer inW.Close()
			for i := range total {
				fmt.Fprintf(inW, "{\"text\":\"item-%d\"}\n", i)
			}
		}()

		done := make(chan int, 1)
		go func() {
			defer outW.Close()
			done <- cli(context.Background(), gim.Request{
				Args:   []string{"filter"},
				Stdin:  inR,
				Stdout: outW,
				Stderr: &stderr,
			})
		}()

		scanner := bufio.NewScanner(outR)
		count := 0
		for scanner.Scan() {
			var rec struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal(scanner.Bytes(), &rec); err != nil {
				t.Fatalf("line %d unmarshal error: %v", count, err)
			}
			want := fmt.Sprintf("ITEM-%d", count)
			if rec.Text != want {
				t.Fatalf("line %d text = %q, want %q", count, rec.Text, want)
			}
			count++
		}
		if err := scanner.Err(); err != nil {
			t.Fatalf("scanner error: %v", err)
		}
		if count != total {
			t.Fatalf("processed %d lines, want %d", count, total)
		}
		if code := <-done; code != gim.ExitOK {
			t.Fatalf("exit code = %d, want %d (stderr=%q)", code, gim.ExitOK, stderr.String())
		}
	})
}

func TestContextTimeoutCancelsSubprocess(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	var stderr bytes.Buffer
	code := gim.Exec(sampleBin)(ctx, gim.Request{
		Args:   []string{"block", "-wait=30s"},
		Stderr: &stderr,
	})
	elapsed := time.Since(start)

	if code == gim.ExitOK {
		t.Fatalf("exit code = %d, want non-zero after timeout", code)
	}
	if elapsed > 5*time.Second {
		t.Fatalf("subprocess took %v to cancel, expected prompt termination", elapsed)
	}
}

func TestPanicRecoveryEndToEnd(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	code := gim.Exec(sampleBin)(context.Background(), gim.Request{
		Args:   []string{"panic"},
		Stdout: &stdout,
		Stderr: &stderr,
	})

	if code != gim.ExitError {
		t.Fatalf("exit code = %d, want %d", code, gim.ExitError)
	}
	if !strings.Contains(stderr.String(), "panic: simulated crash") {
		t.Fatalf("stderr = %q, want recovered panic message", stderr.String())
	}
	if strings.Contains(stderr.String(), "goroutine 1 [running]:") {
		t.Fatalf("stderr leaked raw runtime stack trace: %q", stderr.String())
	}
}

func TestSpecialCharsArgsAndEnv(t *testing.T) {
	t.Parallel()

	wantArgs := []string{"hello world", "key=val=2", `"quoted"`, "測試🚀"}
	wantTag := "env=val 測試"

	var stdout, stderr bytes.Buffer
	code := gim.Exec(sampleBin)(context.Background(), gim.Request{
		Args:   append([]string{"inspect"}, wantArgs...),
		Env:    withEnv(map[string]string{"GIM_TEST_TAG": wantTag}),
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if code != gim.ExitOK {
		t.Fatalf("exit code = %d, want %d (stderr=%q)", code, gim.ExitOK, stderr.String())
	}

	var got struct {
		Args []string `json:"args"`
		Tag  string   `json:"tag"`
	}
	if err := gim.DecodeJSON(&stdout, &got); err != nil {
		t.Fatalf("DecodeJSON() error = %v (stdout=%q)", err, stdout.String())
	}
	if !slices.Equal(got.Args, wantArgs) {
		t.Errorf("args = %#v, want %#v", got.Args, wantArgs)
	}
	if got.Tag != wantTag {
		t.Errorf("tag = %q, want %q", got.Tag, wantTag)
	}
}

func withEnv(extra map[string]string) map[string]string {
	env := make(map[string]string)
	for _, entry := range os.Environ() {
		if k, v, ok := strings.Cut(entry, "="); ok {
			env[k] = v
		}
	}
	maps.Copy(env, extra)
	return env
}
