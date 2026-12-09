# Gim — CLI as a Function for Go

**Gim** 是一個極簡、零反射、無泛型的 Go 命令列介面（CLI）微核心函式庫。它借鏡 `http4k` 的「Server as a Function」組合哲學與 Go 標準庫 `net/http` 的直覺設計，將 CLI 應用收斂為純粹、可組合、易於記憶體內測試的函式單元。

---

## 1. 核心願景與設計哲學

* **CLI 即函式（CLI as a Function）**：將命令列工具視為明確定義輸入與輸出邊界的執行單元，而非綁定全域狀態的終端機腳本。
* **零魔法（Zero Magic）**：不使用反射（Reflection）、Struct Tags 魔法或程式碼生成；所有路由、參數解析與錯誤碼控制皆為明確的 Go 程式碼。
* **無泛型負擔（No Generics）**：核心介面不引入泛型抽象，保持扁平、直白且貼近 Go 標準庫的閱讀體驗。
* **極簡微核心（Minimal Footprint）**：核心與輔助元件維持精簡（3 個實作檔、總計約 400 行），且維持**零第三方依賴**。
* **對稱性與可測性（Symmetry & Testability）**：所有 I/O 透過參數注入，不直接存取 `os.Args`、`os.Stdout` 或 `os.Exit`；支援毫秒級的 In-Memory 單元測試，並透過 `Exec(bin)` 與外部子行程（`os/exec`）共用同一 `Handler` 介面進行合約測試。

---

## 2. 核心抽象模型

Gim 的所有功能皆建立在正交的基礎元件之上：

```go
// Request 封裝單次 CLI 呼叫的所有輸入與輸出串流邊界
type Request struct {
	Args   []string
	Env    map[string]string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Handler 是系統中唯一的執行抽象，回傳值為 POSIX Exit Code
type Handler func(ctx context.Context, req Request) int

// ErrorHandler 提供慣用的 error 回傳寫法，透過 HandleErr 轉接為 Handler
type ErrorHandler func(ctx context.Context, req Request) error

// Middleware 負責橫切關注點（Panic Recovery、計時、全域參數、日誌等）
type Middleware func(Handler) Handler

// Command 承載子命令的中繼資料，作為路由與自動產生 --help 的單一來源
type Command struct {
	Name    string
	Summary string
	Run     Handler
}
```

---

## 3. 核心特性與能力範圍

### 3.1 串流優先與零值安全（Streaming First & Zero-Value Safe）
* 透過在 `Request` 中注入 `Stdin`（`io.Reader`）與 `Stdout`/`Stderr`（`io.Writer`），原生支援即時逐行輸出、進度顯示與大型檔案 Pipe 串流，避免記憶體緩衝瓶頸。
* 提供 `Request.Normalize()`（並於 `Chain`、`Router`、`Exec` 入口自動套用），確保下游 Handler 不會因測試未填寫串流欄位而發生 `nil` panic。

### 3.2 可組合的中介軟體（Composable Middleware）
* 提供 `Chain(h Handler, mws ...Middleware) Handler`，由外而內線性包裝橫切邏輯，並內建 `WithRecovery()` 與 `WithTiming(fn)`。

### 3.3 巢狀子命令、指令路徑與自動 `--help`
* `Router(cmds ...Command) Handler` 本身即是一個 `Handler`，支援任意深度的巢狀子命令組合（如 `app user role list`）。
* 透過 `CommandPath(ctx)` 追蹤已匹配的子命令路徑，並在收到 `-h`、`--help`、`help`、`help <subcmd>` 或無參數時自動排版輸出含 `Usage:` 路徑的說明文件，確保路由與文件同步。

### 3.4 務實的 Flag 解析與錯誤處理策略
* **預設零依賴**：提供 `NewFlagSet` 與 `ParseFlags(fs, req)`（`--help` 統一導向 `req.Stdout` 並回傳 `ExitOK`，解析錯誤導向 `req.Stderr` 並回傳 `ExitUsage`）。
* **慣用 `error` 轉接**：提供 `HandleErr`、`ExitCoder`、`Errorf(code, ...)` 與靜默退出 `Exit(code)`，讓業務層可使用標準 Go `return err` 寫法，同時保留精確 POSIX Exit Code 控制。
* **可選擴充**：不鎖死解析器實作；若需要 POSIX 短長參數合併（如 `-v` / `--verbose`）或寬鬆的參數順序，可直接於業務層替換為 `spf13/pflag`，無需改動 Gim 核心。

### 3.5 邊界對稱與自動化友善
* 提供 `Run(ctx, h)`、`Main(h)`（自動監聽 `SIGINT`/`SIGTERM`）與 `Exec(bin)`（將外部執行檔轉接為 `Handler`）。
* 提供輕量輔助函式 `DecodeJSON`、`WriteJSON`、`Fail`，讓 CLI 工具能輕鬆作為 CI/CD 元件、Unix Filter 或 AI Agent（MCP / Shell Tool）的標準化端點。

---

## 4. 明確的非目標（Non-Goals）

為了維持架構純粹與低維護成本，Gim **刻意不提供**以下功能：

* **不提供 Lens 或雙向資料綁定框架**：資料解析與輸出序列化由明確的函式呼叫處理，不引入函式編程（FP）的高階抽象。
* **不內建互動式 TUI / Prompt 引擎**：Gim 聚焦於單次呼叫、明確輸入輸出的函式模型，不涵蓋多步驟問答或全螢幕終端機介面。
* **不內建 Shell 自動補全生成器**：Bash/Zsh/Fish 補全腳本生成非核心職責（若有需要應由外部工具或上層外殼處理）。
* **不做大而全的 IoC 框架**：Gim 是可組合的函式庫（Library），應用程式的組裝與依賴注入完全由開發者在 `main` 中透過純 Go 閉包（Closure）掌控。

---

## 5. 目標應用場景

1. **自動化與 DevOps 工具**：CI/CD 腳本替代品、容器內單一二進位執行檔、內部維運工具。
2. **資料處理與 Unix Filter**：透過 Stdin/Stdout 串接的 JSON/NDJSON 轉換與過濾工具。
3. **AI Agent 工具端點**：提供穩定 Exit Code 與結構化輸出的本地執行工具。
4. **中小型日常 CLI**：需要清晰子命令結構、高測試覆蓋率，且不希望引入重型框架的開發者工具。
