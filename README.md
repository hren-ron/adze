# adze

A small, hand-written coding agent in Go that runs against a local model.

Design and roadmap: [docs/DESIGN.md](docs/DESIGN.md).

## Requirements

- Go 1.27.2 or newer (`go version`)
- [Ollama](https://ollama.com) or any other server that speaks the OpenAI-compatible
  `/chat/completions` API (LM Studio, llama.cpp server, vLLM, ...)
- A model pulled locally. The default is `qwen3:8b`.

## 1. Start the model server

Pull the model once:

```bash
ollama pull qwen3:8b
```

Start Ollama with a larger context window (the default is too small for an agent).

Windows PowerShell:

```powershell
$env:OLLAMA_CONTEXT_LENGTH = "16384"; ollama serve
```

macOS / Linux:

```bash
OLLAMA_CONTEXT_LENGTH=16384 ollama serve
```

If the Ollama desktop app is already running in the background, quit it first,
otherwise the new setting will not apply (port 11434 is already taken).

Check that the server answers:

```bash
curl http://localhost:11434/v1/models
```

## 2. Run adze

All commands run from the project root, the folder that contains `go.mod`.

Ask a single question:

```bash
go run ./cmd/adze "用 Go 写一个快排"
```

Start an interactive session (no question given):

```bash
go run ./cmd/adze
```

Inside the session:

| Command  | Effect                          |
|----------|---------------------------------|
| `/clear` | start a new conversation        |
| `/help`  | list commands                   |
| `/exit`  | quit (Ctrl-D / Ctrl-Z+Enter too) |

Build a binary instead of `go run`:

```bash
go build -o bin/adze ./cmd/adze
```

On Windows name it `bin/adze.exe`, then run `.\bin\adze.exe`.

## 3. Options

Options go **before** the question. Each can also be set with an environment
variable; a command-line option wins over the variable, and the variable wins
over the built-in default.

| Option     | Environment variable | Default                      |
|------------|----------------------|------------------------------|
| `-url`     | `ADZE_BASE_URL`      | `http://localhost:11434/v1`  |
| `-model`   | `ADZE_MODEL`         | `qwen3:8b`                   |
| `-key`     | `ADZE_API_KEY`       | empty (not needed locally)   |
| `-timeout` | —                    | `5m`                         |

Examples:

```bash
go run ./cmd/adze -model qwen3:4b "hello"
```

```bash
go run ./cmd/adze -url http://localhost:1234/v1 -model qwen3-8b "hello"
```

Setting a variable for the current terminal, Windows PowerShell:

```powershell
$env:ADZE_MODEL = "qwen3:4b"
```

macOS / Linux:

```bash
export ADZE_MODEL=qwen3:4b
```

`go run ./cmd/adze -h` prints every option.

## Read-only tools

Stage 3 adds two tools and support for native tool calls in the
OpenAI-compatible client. CLI tool execution is scheduled for stage 4.

| Tool | Arguments | Result |
|------|-----------|--------|
| `read_file` | `path`, optional `offset` and `limit` | Numbered lines. `offset` is the number of lines to skip. The default page is 200 lines and the result gives the next offset when more lines remain. |
| `list_dir` | `path` (`.` for the working directory) | Immediate children, sorted by name with directories first and marked with `/`. Skips `.git` and `node_modules`. |

Both tools take paths relative to the working directory and reject paths that
escape it, including through symbolic links.

## 4. Tests

Tests use a local fake HTTP server and temporary directories. They require
neither Ollama nor internet access.

```bash
go test ./...
```

Note the three dots: `./...` means "this folder and everything below it";
`./..` would mean the parent folder.

Before each change is considered done:

```bash
gofmt -l .
```

```bash
go vet ./...
```

```bash
go test ./...
```

## Troubleshooting

| Message | Cause |
|---------|-------|
| `connect: connection refused` | the model server is not running, or `-url` is wrong |
| `HTTP 404 ... model "x" not found` | the model is not pulled; run `ollama pull x` |
| `HTTP 400 ... model is required` | the model name reached the server empty; check `-model` and the argument order of `llm.New` |
| `flag provided but not defined: -x` | that option does not exist; run with `-h` |
| `"./..." matched no packages` / `no Go files` | not running from the folder with `go.mod`, or typed `./..` |
| Answer starts with a long `<think>` block | qwen3's thinking mode; expected for now |
