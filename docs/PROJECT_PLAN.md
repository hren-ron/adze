# adze 项目规划大纲（交接文档）

这份文档是给「下一个接手写代码的人或模型」看的：读它就能知道项目现在做到哪、按什么规矩写、下一步写什么、怎么验收。
`docs/DESIGN.md` 写的是「为什么这样分阶段」，本文写的是「现在是什么状态、接下来具体怎么落地」。

---

## 0. 接手前先读这三个文件

1. `README.md` —— 怎么跑、怎么测、有哪些选项。
2. `docs/DESIGN.md` —— agent 的本质与九个阶段的完整设想。
3. 本文件 —— 当前进度、代码约定、每个阶段的具体接口草图与验收标准。

开工时只说「做阶段 N」就够了，不要一次跨多个阶段。**一次只做一个功能**是本项目的硬规矩，因为这个项目同时也是一个 Go 学习项目。

---

## 1. 项目定位与硬约束

- **是什么**：一个用 Go 手写的、本地运行的轻量级 coding agent，结构上参考 Codex 与 Claude Code。
- **模型**：本地小模型为主，默认 `qwen3:8b`（Ollama，16K 上下文）。跑在 Windows（RTX 4060 8GB / 32GB 内存）和 Apple Silicon Mac 两块机器上。
- **协议**：只用 OpenAI 兼容的 `/chat/completions`。不绑定某一家服务，换 Ollama / LM Studio / llama.cpp / vLLM 只改 `-url` 和 `-m`。
- **只依赖 Go 标准库**。除非阶段明确说明（比如 TUI 用 bubbletea），否则不加第三方依赖。`go.mod` 目前没有任何 `require`。
- **学习属性**：用户正在学 Go。代码要写得清楚直白，宁可多几行也不要用晦涩技巧；每个新的 Go 概念第一次出现时，用英文注释解释它是什么。


---

## 2. 当前进度（阶段 0–2 已完成）

| 阶段 | 内容 | 状态 |
|---|---|---|
| 0 | 项目骨架、`go mod init`、`cmd/adze/main.go` | 完成 |
| 1 | 单轮对话：`internal/llm` 的最小 HTTP 客户端 | 完成 |
| 2 | 多轮对话 REPL：`/clear` `/help` `/exit` | 完成 |
| 3–9 | 工具系统、agent 循环、写类工具、权限、流式、上下文管理、进阶 | 未开始 |

### 现有代码速览

```
cmd/adze/main.go        flag 解析、环境变量回退、单次提问 askOnce、无参数则进 runREPL
cmd/adze/repl.go        systemPrompt 常量、runREPL、handleCommand
internal/llm/types.go   Message{Role, Content}、chatRequest、chatResponse
internal/llm/client.go  Client{BaseURL, APIKey, Model, Temperature, HTTP}
                        New(baseURL, apiKey, model) *Client
                        (*Client).Chat(ctx, []Message) (Message, error)
```

必须知道的现状细节：

- `llm.Message` 目前**只有** `Role` 和 `Content` 两个字段，还不能表达工具调用。
- `Chat` 是**非流式**的，`Stream: false`；温度固定 `0.2`；超时由调用方的 `context` 控制。
- `systemPrompt` 目前只有两句话，不含工作目录、操作系统和工具说明。
- `runREPL(client, out, timeout)` 自己创建 `bufio.Scanner` 读 `os.Stdin`，历史切片由它持有，初始有一条 system 消息。
  - 请求出错时会把刚追加的 user 消息弹掉（不留悬空的 user 消息）。
- 测试全部用 `httptest.NewServer` 起假服务器，不依赖真实模型；`repl_test.go` 用表驱动测试。
- 没有 `internal/config`、`internal/tools`、`internal/permission`、`internal/agent` 目录，它们从阶段 3 开始建。

### 已完成阶段的验收命令

```bash
gofmt -l .        # 应输出为空
go vet ./...
go test ./...
```

---

## 3. 架构与依赖方向

```
cmd/adze/main.go       命令行入口：解析参数、组装各部件、启动 REPL
internal/config        配置（环境变量 + 命令行参数）          —— 阶段 6 或 9 再抽出来也行
internal/llm           与模型通信（请求、响应、工具调用协议、流式）
internal/tools         工具接口 + 具体工具（读、列、搜、写、改、跑命令）
internal/permission    执行前的权限审批
internal/agent         循环本身：调模型、执行工具、维护历史、裁剪上下文
```

依赖规则（单向，不许反过来）：

```
cmd/adze  ──▶  agent  ──▶  llm
               │  ├──▶  tools
               │  └──▶  permission
```

- `llm` 不知道 agent、tools 的存在。
- `tools` 不 import `llm`，也不 import `agent`。工具的参数结构用 `json.RawMessage`，工具的规格由 `agent` 转换成 `llm.Tool`。
- 审批入口在 `agent` 执行工具之前，是**唯一**一层，不在每个工具内部各写一遍。
- `internal/` 下的包只允许本项目引用，这是 Go 编译器强制的。

### 为了可测试性，agent 依赖一个小接口

```go
// internal/agent/agent.go
// Chatter is the part of llm.Client the loop actually needs. Tests swap in a
// scripted fake so the whole loop runs without HTTP or a real model.
type Chatter interface {
    Chat(ctx context.Context, msgs []llm.Message, tools []llm.Tool) (llm.Message, error)
}
```

`*llm.Client` 天然满足它；`agent` 的单元测试用一个按顺序吐出预设回复的假实现，不写任何 HTTP。

---

## 4. 开发规约（必须遵守）

### 4.1 代码与注释

- **所有 `.go` 文件里的注释一律用英文**，并且是「教学式」的：第一次出现的 Go 概念（interface、iota、channel、`select`、`signal.NotifyContext`……）要用一两句话解释它。
- 面对用户的中文说明、阶段总结、问题解释用**中文**。
- 命名跟现有代码保持一致：导出类型用简短名词（`Client`、`Message`、`Tool`、`Registry`），未导出的结构体用小写。
- 错误一律用 `fmt.Errorf("动词短语: %w", err)` 包装，带上下文，方便判断是网络问题、HTTP 状态问题还是解析问题。
- 不设 `http.Client.Timeout`，超时交给 `context`。
- 代码保持 `gofmt` 干净。习惯用 `gofmt -w .` 或 `go fmt ./...` 格式化。

### 4.2 测试

- 每个新功能都带测试；网络部分用 `httptest` 假服务器；agent 循环用 `Chatter` 假实现；多分支的函数用表驱动测试（参考 `repl_test.go`）。
- 测试必须**不需要真实模型、不需要网络**就能通过。
- 测试函数名说明行为：`TestChatHTTPError`、`TestHandleCommand`。
- 修改接口（例如给 `Chat` 加参数）时要同步改旧测试，保持全绿。

### 4.3 每个阶段的完成定义（DoD）

1. 代码实现且注释齐全；
2. `gofmt -l .` 输出为空；
3. `go vet ./...` 无警告；
4. `go test ./...` 全部通过；
5. 用真实模型（`qwen3:8b`）手动跑一遍该阶段的验收场景；
6. 更新 `README.md`（新选项、新命令、新工具）并在回复里用中文说明本阶段学了哪些 Go 概念；
7. **不要 git commit、不要 push**。文件写完、测试过了就停下，由用户自己提交。

### 4.4 平台注意

- 必须同时能在 Windows（PowerShell）和 macOS 上构建运行。路径处理一律用 `path/filepath`，不要手拼 `/`。
- 需要区分平台时用 `runtime.GOOS`，不要用 build tag（除非真的没办法）。
- 终端的 Ctrl-C、Ctrl-D 行为在两边略有差异，阶段 7 要实测。

---

## 5. 阶段路线图（3–9）

下面每个阶段给出：目标、改动文件、接口草图、实现要点、测试、验收。
**接口草图只是方向，写代码时可以微调，但依赖方向和职责划分不要动。**

---

### 阶段 3：工具系统（只读工具）

**目标**：模型能主动读文件、看目录，而不是凭空猜测。

**改动文件**

- `internal/llm/types.go`：扩展 `Message`、新增 `Tool` 相关类型。
- `internal/llm/client.go`：`Chat` 增加 `tools []llm.Tool` 参数，请求体带上 `tools`。
- 新建 `internal/tools/tool.go`：`Tool` 接口、注册表。
- 新建 `internal/tools/read.go`（`read_file`）、`internal/tools/list.go`（`list_dir`）。
- 新建 `internal/tools/tool_test.go`、各工具的测试。
- 本阶段先不改 `cmd/adze` 的交互流程，工具由 `agent` 在阶段 4 接入。

**llm 包的类型草图**

```go
// Message gains tool-call fields. omitempty keeps them out of the JSON
// for ordinary user/assistant text messages.
type Message struct {
    Role       string     `json:"role"` // system, user, assistant, tool
    Content    string     `json:"content"`
    ToolCalls  []ToolCall `json:"tool_calls,omitempty"`  // assistant's request to run tools
    ToolCallID string     `json:"tool_call_id,omitempty"` // on role="tool" results
}

type ToolCall struct {
    ID       string       `json:"id"`
    Type     string       `json:"type"` // always "function"
    Function FunctionCall `json:"function"`
}

type FunctionCall struct {
    Name      string `json:"name"`
    Arguments string `json:"arguments"` // JSON text; parsed by the tool, not by llm
}

// Tool is the JSON-schema description of a callable tool sent to the model.
type Tool struct {
    Type     string      `json:"type"` // "function"
    Function FunctionDef `json:"function"`
}

type FunctionDef struct {
    Name        string `json:"name"`
    Description string `json:"description"`
    Parameters  any    `json:"parameters"` // a JSON Schema object
}

func (c *Client) Chat(ctx context.Context, msgs []Message, tools []Tool) (Message, error)
```

**tools 包的接口草图**

```go
// Tool is one capability the model can ask for. Implementations parse their
// own arguments; the registry and the agent stay generic through this interface.
type Tool interface {
    Name() string
    Description() string
    Parameters() json.RawMessage // JSON Schema describing the arguments
    ReadOnly() bool              // read-only tools never need permission
    Run(ctx context.Context, args json.RawMessage) (string, error)
}

type Registry struct {
    tools map[string]Tool
}
func NewRegistry(ts ...Tool) *Registry
func (r *Registry) Get(name string) (Tool, bool)
func (r *Registry) All() []Tool
```

**两个只读工具**

| 工具 | 参数 | 行为 |
|---|---|---|
| `read_file` | `{path, offset, limit}` | 输出带行号；默认最多 200 行，返回结果里告诉模型还有没有更多 |
| `list_dir` | `{path}` | 目录在前、文件在后，目录名带 `/`；跳过 `.git`、`node_modules` |

**实现要点**

- **原生工具调用优先**：用 OpenAI 协议的 `tools` + `tool_calls`。qwen3:8b 支持；如果实测某个模型不支持，再在阶段 8 做「让模型输出 JSON 再自己解析」的退化方案，不要一开始就做两套。
- 给模型的 `Parameters` 是 JSON Schema（`type: object`, `properties`, `required`），作为 `json.RawMessage` 原样嵌入。
- **路径限制**：所有路径都要经过一个公共函数解析，绝对路径和 `../` 越界一律拒绝，报错文本要说清楚允许的根目录在哪。建议单独放 `internal/tools/paths.go`，便于阶段 5、6 复用。
- 工具执行返回 `error` 时，**不要把程序弄崩**：由 agent 把错误文本当作工具结果交回给模型，让它自己修正参数。
- 工具描述要短、要具体，小模型才不容易选错。
- `qwen3` 可能输出 `<think>...</think>` 块；本阶段不处理，在阶段 7 显示层统一处理。

**测试**：`httptest` 服务器检查请求体里 `tools` 数组和 `tool_calls` 解析；`read_file` 的分页、行号、越界；`list_dir` 排序；注册表按名字查找、找不到。

**验收**：给模型工具后问「cmd/adze/main.go 的 main 函数做了什么」，模型先调用 `read_file`（或先 `list_dir` 再 `read_file`），然后回答。

**Go 概念**：`interface` 与隐式实现、`map`、`any`、`json.RawMessage`、`json.Unmarshal`、`path/filepath`（`Abs`、`Rel`、`Clean`）。

---

### 阶段 4：agent 循环（核心）

**目标**：模型能连续调用多个工具，直到完成任务。

**改动文件**

- 新建 `internal/agent/agent.go`（循环、系统提示构造）、`agent_test.go`。
- 修改 `cmd/adze/main.go`、`cmd/adze/repl.go`：REPL 和单次提问都改为通过 agent 运行，不再直接调 `client.Chat`。
- `internal/tools` 无需改动。

**接口草图**

```go
type Agent struct {
    Chat     Chatter
    Tools    *tools.Registry
    Out      io.Writer
    MaxTurns int    // e.g. 20
    Prompt   string // base system prompt built by the caller (cwd, OS, rules)
}

// Run drives the loop until the model answers without tool calls or MaxTurns.
// It returns the updated history; it never mutates the caller's slice in place.
func (a *Agent) Run(ctx context.Context, history []llm.Message) ([]llm.Message, error)
```

**实现要点**

- 循环：发请求 → 追加 assistant 消息 → 若有 `ToolCalls` 就逐个执行、把每个结果作为 `role: "tool"` 消息追加（必须带对应的 `ToolCallID`）→ 再发请求；没有 `ToolCalls` 就结束。
- **消息成对**：assistant 的 `tool_calls` 和随后的 `tool` 结果必须成对、紧邻，顺序不能乱，否则接口报 400。这是一个关键不变量，写一个辅助函数检查它，并在测试里覆盖。
- 模型没给工具调用 ID 时，自己生成一个（比如 `call_1`、`call_2`）。
- 一轮里有多个工具调用时，**全部执行完**再发下一次请求。
- 未知工具名：把「没有这个工具」作为工具结果交回，别报错退出。
- 最大轮数保护：到达上限时返回明确的错误，历史保持合法。
- 每次工具调用打印一行提示（写到 `a.Out`），格式简短，例如 `· read_file cmd/adze/main.go`，让用户看得见 agent 在做什么。
- 系统提示包含：身份（adze）、工作目录、操作系统、先调查再动手、任务完成后简短总结、用用户的语言回答。动态内容由 `cmd/adze` 组装后传入 `Prompt`。
- `qwen3` 的 `<think>` 内容在显示时暂时保留（不解析），阶段 7 再统一处理。

**测试**：用假 `Chatter` 按顺序返回「先调工具、再调工具、最后纯文本」，断言：工具调用被正确执行、历史里 tool 消息的 `ToolCallID` 对得上、轮数上限生效、未知工具不崩、工具报错被交回模型。

**验收**：「看看项目结构，然后解释入口」这类需要多次工具调用的任务能完成。

**Go 概念**：把前几个阶段组合起来；`errors.New`、`fmt.Fprintf(io.Writer)`。

---

### 阶段 5：写类工具（能真正改代码）

**目标**：能新建文件、修改文件、运行命令、搜索。

**改动文件**

- 新建 `internal/tools/write.go`（`write_file`）、`internal/tools/edit.go`（`edit_file`）、`internal/tools/bash.go`（`bash`）、`internal/tools/search.go`（`grep`、`glob`）。
- 如工具数量变多，拆成每个工具一个文件，注册表在 `internal/tools/registry.go`。
- `cmd/adze` 中把新工具注册进去。

**工具规格**

| 工具 | 参数 | 行为与限制 |
|---|---|---|
| `write_file` | `{path, content}` | 新建或整体覆盖，自动建父目录；路径仍受工作目录限制 |
| `edit_file` | `{path, old, new}` | 精确字符串替换；`old` 必须**恰好出现一次**，0 次或多次时返回可操作的错误 |
| `bash` | `{command, timeout_s?}` | 在工作目录下执行；默认超时 60s（上限 300s）；合并 stdout+stderr；输出超过约 30KB 截断并注明省略量 |
| `grep` | `{pattern, path?, glob?, max_results?}` | Go `regexp` 语法，按行匹配；默认最多 100 条；跳过二进制文件与 `.git`、`node_modules` |
| `glob` | `{pattern}` | 支持 `**` 通配；结果排序；设上限 |

**实现要点**

- 小模型写整份长文件容易漏行、写 diff 算错行号，所以编辑只用「唯一字符串替换」，`edit_file` 报错时要告诉模型它给的片段出现了几次、建议多看几行上下文。
- `bash` 用 `os/exec.CommandContext`；超时要能真的杀掉子进程（注意子进程可能派生孙进程）。平台差异：Unix 用 `sh -c`，Windows 用 `cmd /c`；在 README 里注明。
- 输出截断按 **rune（字符）** 来切，别把中文切坏；保留开头和结尾、中间标注省略了多少。
- 所有写操作、搜索都要保证不会把文件写到工作目录之外。
- 这些工具 `ReadOnly()` 返回 `false`（`grep`、`glob` 返回 `true`）。

**测试**：`edit_file` 的 0 次 / 1 次 / 多次命中；`write_file` 建目录；`bash` 超时与截断、退出码非零时输出仍返回给模型；`grep` 跳过二进制和依赖目录；`glob` 的 `**`；rune 截断不切坏中文。

**验收**：让它「新建 hello.go，加一个加法函数和测试，然后跑 go test」，能完整走通（此时还在 full-auto 或直接放行阶段，权限在下一阶段加）。

**Go 概念**：`os/exec`、`CommandContext`、`context.WithTimeout`、`regexp`、`filepath.WalkDir`、`fs.DirEntry`、闭包、`runtime.GOOS`。


---

### 阶段 6：权限与安全

**目标**：危险操作先问人。

**改动文件**

- 新建 `internal/permission/permission.go`、`permission_test.go`。
- 修改 `internal/agent`：执行工具前调用审批。
- 修改 `cmd/adze/main.go`：新增 `-mode` 选项，默认 `ask`；修改 `repl.go`：新增 `/mode` 命令。
- **输入源统一**：现在 `runREPL` 自己创建 `bufio.Scanner` 读 `os.Stdin`。审批确认也读同一个输入源，所以先抽出一个 `LineReader`（或直接把 scanner 传给需要它的地方），绝不能让两处各自包一层 `os.Stdin` 缓冲，否则会吃掉用户输入。

**接口草图**

```go
type Mode int
const (
    ModeAsk Mode = iota      // ask before writes and commands
    ModeAutoEdit              // writes auto-approved, commands still ask
    ModeFullAuto              // everything approved
)
func (m Mode) String() string
func ParseMode(s string) (Mode, error) // "ask", "auto-edit", "full-auto"

// ConfirmFunc asks the user one question; supplied by cmd/adze (the only
// place that owns the terminal).
type ConfirmFunc func(ctx context.Context, tool string, summary string) (bool, error)

type Policy struct {
    Mode   Mode
    Always map[string]bool // tools approved for the rest of this session
    Confirm ConfirmFunc
}

// Allow decides whether tool may run. args is the raw JSON so the policy can
// inspect the command or path before deciding.
func (p *Policy) Allow(ctx context.Context, t tools.Tool, args json.RawMessage) (bool, error)
```

**实现要点**

- 只读工具永远放行（`t.ReadOnly()`）。
- `ask`：读写、命令都问；`auto-edit`：写文件放行、命令问；`full-auto`：只读放行、其余放行。
- 用户回答 `y` 允许，`a` 表示「本次会话总是允许这个工具」（记入 `Always`），其他为拒绝。
- 拒绝时把「用户拒绝」作为工具结果告诉模型，让它换思路，不要反复重试。
- 再叠加一层**硬规则**（不看模式，永远生效）：路径必须落在工作目录内；危险命令黑名单（如 `rm -rf /`、`sudo`、`shutdown`、`mkfs`、`curl … | sh` 之类）直接拒绝。注意黑名单只是提高门槛，不是沙箱（沙箱在阶段 9）。
- `/mode` 显示当前模式；`/mode full-auto` 可临时切换。

**测试**：各模式 × 只读/写/命令 的放行矩阵；「总是允许」后不再询问；拒绝的结果文本；危险命令黑名单；越界路径；`ParseMode` 非法输入报错。

**验收**：`ask` 模式下改文件会询问；选「总是允许」后同类操作不再问；`/mode` 能切换。

**Go 概念**：`const` 与 `iota`、`String()` 方法让枚举好打印、函数类型作回调、把「怎么问用户」从核心逻辑里注入。

---

### 阶段 7：流式输出与中断

**目标**：边生成边显示；按 Ctrl-C 只中断当前任务，不退出程序。

**改动文件**

- `internal/llm/client.go`（或新建 `stream.go`）：新增 `ChatStream`。
- `internal/llm/types.go`：流式响应结构（`choices[0].delta`）。
- `internal/agent`：改用流式；处理取消后的历史修补。
- `cmd/adze/repl.go`：每轮对话创建可取消的 context，并用 `signal.NotifyContext` 捕获 Ctrl-C。

**接口草图**

```go
// ChatStream sends the request with "stream": true and calls onDelta for each
// chunk. The returned Message is assembled from all chunks, including tool calls.
type Delta struct {
    Content   string
    ToolCalls []ToolCallDelta
}
type ToolCallDelta struct {
    Index    int    // which tool call this fragment belongs to
    ID       string
    Name     string
    Arguments string
}
func (c *Client) ChatStream(ctx context.Context, msgs []Message, tools []Tool,
    onDelta func(Delta)) (Message, error)
```

**实现要点**

- 逐行读 SSE：`data: {...}`，遇到 `data: [DONE]` 结束；空行忽略；以 `event:` 开头的行忽略。
- 文本增量直接打印（通过回调，`llm` 不直接写 `os.Stdout`）。
- **工具调用是分片到达的**：`delta.tool_calls` 的每一项带 `index`，要按 `index` 累积 `id`、`function.name` 和 `function.arguments` 字符串，全部结束后再 `json.Unmarshal` 成完整 `ToolCall`。这是本阶段最容易出 bug 的地方，必须有测试。
- `signal.NotifyContext(context.Background(), os.Interrupt)` 每次用户提问创建一个；被取消后打印 `interrupted`，不退出 REPL。
- **中断后修补历史**：如果 assistant 消息里有 `tool_calls` 但还没得到全部 `tool` 结果，补一条「已中断」的 `role: "tool"` 结果（或整对丢弃），保证下一轮请求合法。
- 流式请求中途出错（读 body 失败、SSE 格式坏）要返回带上下文的错误，不能打印半截就悄悄结束。
- 处理 `qwen3` 的 `<think>...</think>`：显示增量时可以进入「思考中」状态（比如灰色或干脆不打印），只把正式回答展示出来；最简单做法是先缓冲到 `</think>` 之后才开始打印。做成一个小的显示过滤函数并带测试。

**测试**：假服务器分片返回文本和工具调用（参数被拆成多段、多个工具交错返回），断言拼出的 `Message` 正确；`[DONE]` 结束；中途错误；取消 context 后返回 `context.Canceled`；历史修补函数保证不变量。

**验收**：回答逐字出现；生成中点 Ctrl-C 立即停止，`interrupted` 后还能继续下一轮；工具调用参数分片时也能正确执行。

**Go 概念**：goroutine（只在需要时用）、`bufio.Reader` 逐行读、`context.WithCancel`、`os/signal` 与 `signal.NotifyContext`、`errors.Is(err, context.Canceled)`。

---

### 阶段 8：上下文管理（小模型的关键）

**目标**：长时间使用不爆上下文；大文件不一次灌满。

**改动文件**

- 新建 `internal/agent/context.go`（估算、裁剪、truncate 工具输出）、`context_test.go`。
- 新建 `internal/prompt` 或直接在 `cmd/adze` 里查找 `AGENTS.md` 并拼进系统提示。
- `cmd/adze/main.go`：新增 `-ctx` 选项（默认 16384）或读取模型上下文设置，留出回答预算（如 4096）。

**实现要点**

- **token 估算**：不引入 tokenizer。保守估计：中文字符约 1 token/字，英文约 4 字符/token。可以先用 `len([]rune(s))` 作为上界估算，简单可靠。写成 `EstimateTokens(string) int` 并测试。
- **裁剪策略**：超过预算（`ctx - 预留回答`）时，以「用户消息」为边界，从最旧的整轮开始丢；**永远保留** system 消息和最近一轮。绝不把 assistant（带 `tool_calls`）和它的 `tool` 结果拆散。
- **工具输出截断**：统一在 agent 收到工具结果后做。超过上限（例如 8000 字符）就保留开头和结尾、中间写省略了多少字符；按 rune 切。
- `read_file` 默认行数调低到 100–200 行，结果里提示如何用 `offset` 继续读。
- 启动时从当前工作目录向上逐级查找 `AGENTS.md`（直到根目录或遇到 `.git` 目录），找到就把内容附加到系统提示里，注明「以下是本仓库的项目约定」。
- 系统提示精简：工具描述已经由 `tools` 字段给了模型，提示里不要再重复一遍工具列表。
- 温度保持低（0.2 或更低）。

**测试**：估算函数的几个样例（纯英文、纯中文、混合）；裁剪后历史仍以 system 开头、工具调用成对、不超过预算；截断函数保留头尾、不切坏中文、省略量数字正确；`AGENTS.md` 向上查找（用 `t.TempDir()` 造目录树）。

**验收**：连续问十几个问题不报上下文超限；读一个 2000 行的文件不会一次灌满上下文，模型能用 `offset` 继续读。

**Go 概念**：`rune` 与 UTF-8（`[]rune(s)`、`utf8.RuneCountInString`）、字符串切片与字符串拼接（`strings.Builder`）、`os.Getwd`、`filepath.Dir` 向上遍历。

---

### 阶段 9：可选进阶（按兴趣挑，每个都是独立功能）

每个功能做完都要满足第 4.3 节的 DoD。推荐顺序：配置文件 → 会话持久化 → 计划工具 → 子 agent → hooks → MCP → TUI → 沙箱。

| 功能 | 要点 |
|---|---|
| 配置文件 | `~/.adze/config.json`（或 macOS 的 `~/Library/Application Support/adze/`）；优先级：命令行 > 环境变量 > 配置文件 > 内置默认。抽出 `internal/config` |
| 会话持久化 | 历史以 JSONL 追加写到会话目录，`--resume` 恢复；工具调用成对不变量在落盘/恢复时也要保持 |
| 计划工具 | 给模型一个 `todo` 工具维护待办清单，长任务更稳；清单显示在 REPL 输出里 |
| 子 agent | 用独立上下文做调研，只把结论带回主对话；复用 `Agent.Run`，工具集只给只读工具 |
| hooks | 工具执行前后调用用户脚本（如 `pre_tool_use`、`post_tool_use`），失败不阻断主流程除非配置为阻断 |
| MCP 客户端 | 通过 stdio 的 JSON-RPC 连接外部工具服务器，把外部工具注册进 `tools.Registry` |
| TUI | 用 bubbletea 做全屏界面，这是第一个第三方依赖 |
| 沙箱 | macOS 的 seatbelt（`sandbox-exec`）、Linux 的 landlock；Windows 暂不做 |

---

## 6. 设计决策记录

| 决策 | 原因 |
|---|---|
| 只走 OpenAI 兼容 `/chat/completions` | 换服务只改 `-url`、`-m`，代码不动 |
| `http.Client` 不设 `Timeout`，用 `context` | agent 一次运行可能几分钟；单次请求的超时由调用方决定 |
| 工具参数用 `json.RawMessage` 交给工具自己解析 | 注册表和 agent 不知道各工具的参数结构，保持通用 |
| 工具接口里带 `ReadOnly()` | 权限层只看这一个标志就知道要不要问用户 |
| `tools` 不 import `llm` | 单一依赖方向；规格转换放在 agent |
| agent 依赖 `Chatter` 接口而非 `*llm.Client` | 单测注入脚本化假实现，循环逻辑不依赖网络 |
| `edit_file` 用唯一字符串替换 | 小模型写 diff 和行号不可靠 |
| 裁剪历史以用户消息为边界 | 保证 tool_calls 与 tool 结果成对 |
| 权限是 agent 里唯一入口 | 不在每个工具里重复写检查 |
| 不做任何 git 提交 | 项目由用户自己管理版本 |

---

## 7. 常见坑（提前记下）

1. **tool_calls 和 tool 消息的顺序/数量不对** → 接口 400。写完每次历史修改后都跑一遍成对检查。
2. **流式工具调用参数分片** → 必须按 `index` 累积，不能每个 chunk 覆盖。
3. **两处同时读 `os.Stdin`** → 输入被吞。阶段 6 之前统一成一个输入源。
4. **按字节截断中文** → 乱码。所有截断按 rune。
5. **`bufio.Scanner` 默认 64KB 上限** → `repl.go` 已经调大 Buffer，新写的读输入代码也要注意。
6. **`qwen3` 的 `<think>` 块** → 显示层过滤，别把它当回答内容。
7. **Windows 的 shell** → `bash` 工具在 Windows 上用 `cmd /c`，README 要写清楚。
8. **`go run ./cmd/adze` 的 `./...` 和 `./..`** → 必须从有 `go.mod` 的目录运行。

---

## 8. 给下一个模型的开工提示（可直接粘贴）

> 这个项目是 adze，一个用 Go 手写的本地 coding agent。请先读 `README.md`、`docs/DESIGN.md` 和 `docs/PROJECT_PLAN.md`，再读 `cmd/adze/`、`internal/llm/` 的全部代码。
>
> 请按 `docs/PROJECT_PLAN.md` 第 5 节从 **阶段 N** 开始实现，只做这一个阶段，不要顺手做后面的阶段。
> 遵守第 4 节的全部规约：英文教学式注释、标准库优先、每个功能带不依赖真实模型的测试、改完跑 `gofmt -l .`、`go vet ./...`、`go test ./...`、更新 README、不要 git commit。
> 接口草图可作为参考，实现时若有更合适的写法请按现有代码风格微调，并在回复里用中文说明改了哪里、学到了哪些 Go 概念。