# Gim — CLI as a Function for Go

**Gim** 是一個極簡、零反射、無泛型、零第三方依賴的 Go CLI 微核心函式庫。它將命令列程式抽象為純粹的 `Handler` 函式，讓巢狀子命令路由、中介軟體組合、串流處理、In-Memory 單元測試與外部子行程合約測試共用同一介面。

設計哲學與邊界詳見 [docs/GOAL.md](docs/GOAL.md)。

## 安裝與環境需求

- **Go 版本**：Go 1.27+（使用了標準庫 `slices.Backward` 與 `errors.AsType`）
- **第三方依賴**：無（純 Go 標準庫）

```sh
go get github.com/slime21023/gim
```

## 核心型別

```go
type Request struct {
	Args   []string
	Env    map[string]string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

type Handler func(ctx context.Context, req Request) int
type ErrorHandler func(ctx context.Context, req Request) error
type Middleware func(Handler) Handler

type Command struct {
	Name    string
	Summary string
	Run     Handler
}
```

## 快速上手

```go
package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/slime21023/gim"
)

func main() {
	roleRouter := gim.Router(
		gim.Command{
			Name:    "list",
			Summary: "List assigned roles",
			Run: gim.HandleErr(func(ctx context.Context, req gim.Request) error {
				fs := gim.NewFlagSet(strings.Join(gim.CommandPath(ctx), " "), req)
				format := fs.String("format", "text", "output format (text|json)")
				if code, ok := gim.ParseFlags(fs, req); !ok {
					return gim.Exit(code)
				}
				if *format == "json" {
					return gim.WriteJSON(req.Stdout, []string{"admin", "viewer"})
				}
				fmt.Fprintln(req.Stdout, "admin,viewer")
				return nil
			}),
		},
	)

	userRouter := gim.Router(
		gim.Command{Name: "role", Summary: "Manage user roles", Run: roleRouter},
	)

	app := gim.Chain(
		gim.Router(
			gim.Command{Name: "user", Summary: "Manage users", Run: userRouter},
			gim.Command{
				Name:    "echo",
				Summary: "Echo JSON from stdin",
				Run: gim.HandleErr(func(_ context.Context, req gim.Request) error {
					var v map[string]any
					if err := gim.DecodeJSON(req.Stdin, &v); err != nil {
						return gim.Errorf(gim.ExitUsage, "invalid json: %w", err)
					}
					return gim.WriteJSON(req.Stdout, v)
				}),
			},
		),
		gim.WithRecovery(),
	)

	gim.Main(app)
}
```

## 全域 Flag Middleware 慣用模式

需要支援子命令前的全域參數（例如 `app -v ping`）時，可透過薄層 Middleware 解析並將設定存入 `ctx`：

```go
type verboseKey struct{}

func withGlobalFlags(next gim.Handler) gim.Handler {
	return func(ctx context.Context, req gim.Request) int {
		fs := gim.NewFlagSet("app", req)
		verbose := fs.Bool("v", false, "enable verbose output")
		if code, ok := gim.ParseFlags(fs, req); !ok {
			return code
		}
		sub := req
		sub.Args = fs.Args()
		return next(context.WithValue(ctx, verboseKey{}, *verbose), sub)
	}
}
```

## 對稱測試（In-Memory 與 `os/exec`）

`Router`、`Chain` 與 `Exec` 皆會自動正規化零值 `Request`（將 `nil` 的串流補齊為空 Reader / `io.Discard`），測試時只需填寫關心的欄位；同時 `gim.Exec(bin)` 也回傳 `gim.Handler`，讓同一組測試套件可同時驗證 In-Memory 與編譯後的真實執行檔：

```go
func verifyCLI(t *testing.T, h gim.Handler) {
	t.Helper()
	var stdout bytes.Buffer
	code := h(context.Background(), gim.Request{
		Args:   []string{"user", "role", "list", "-format=json"},
		Stdout: &stdout,
	})
	if code != gim.ExitOK || stdout.String() != "[\"admin\",\"viewer\"]\n" {
		t.Fatalf("unexpected result: code=%d stdout=%q", code, stdout.String())
	}
}
```

## API 速查表

| 類別 | 符號 | 說明 |
| :--- | :--- | :--- |
| **Exit Codes** | `ExitOK` (`0`), `ExitError` (`1`), `ExitUsage` (`2`) | 標準 POSIX 退出碼常數 |
| **核心請求** | `Request.Getenv(key)`, `Request.Normalize()` | 安全讀取環境變數、補齊 `nil` I/O 串流 |
| **組合與路由** | `Chain(h, mws...)`, `Router(cmds...)`, `CommandPath(ctx)` | 由外而內組合 Middleware、遞迴子命令路由與路徑追蹤 |
| **錯誤適配** | `HandleErr(fn)`, `Errorf(code, ...)`, `Exit(code)`, `ExitCoder` | 讓業務邏輯以 `return err` 撰寫、自動對應退出碼或靜默結束 |
| **內建 Middleware** | `WithRecovery()`, `WithTiming(fn)` | Panic 攔截與耗時量測 |
| **I/O 與 Flag** | `NewFlagSet`, `ParseFlags`, `DecodeJSON`, `WriteJSON`, `Fail` | 標準庫 Flag 解析（`--help` 導向 `Stdout` 回傳 `ExitOK`、錯誤導向 `Stderr`）與 JSON/錯誤輸出 |
| **邊界轉接** | `Run(ctx, h)`, `Main(h)`, `Exec(bin)` | 真實 OS 行程（含 `SIGINT`/`SIGTERM`）與外部子行程對稱執行 |

## 開發與品質檢查（mise）

本專案透過 [mise.toml](mise.toml) 管理 Go 與 `golangci-lint`（設定於 [.golangci.yml](.golangci.yml)）：

```sh
mise install
mise run check            # 執行 fmt:check、lint 與單元測試
mise run test:integration # 執行獨立二進位檔端對端整合測試
mise run check:all        # 執行全部檢查（含整合測試）
mise run docs:serve       # 本機預覽 Docsify 文件站（http://localhost:3000）
```

## License

本專案採用 [MIT License](LICENSE) 授權。
