package main

import (
	"adze/internal/llm"
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

const systemPrompt = `
You are adze, a coding agent running in the user's terminal.
Be concise and answer in the same language the user writes in.
`

func runREPL(client *llm.Client, out io.Writer, timeout time.Duration) {
	sc := bufio.NewScanner(os.Stdin)

	// A single input line may be longer than Scanner's 65 KB default
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	history := []llm.Message{
		{Role: "system", Content: systemPrompt},
	}

	fmt.Fprintf(out, "adze model %s /help for commands,  Ctrl-D to quit\n", client.Model)

	for {
		fmt.Fprint(out, "\n>")
		if !sc.Scan() { // false means end of input(Ctrl-D) or read error
			fmt.Fprintln(out)
			return
		}

		line := strings.TrimSpace(sc.Text())

		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, "/"):
			var exit bool
			history, exit = handleCommand(line, history, out)
			if exit {
				return
			}
			continue
		}

		history = append(history, llm.Message{Role: "user", Content: line})

		ctx, cancel := context.WithTimeout(context.Background(), timeout)

		//fmt.Fprintf(out, "[sending %d messages]\n", len(history))
		reply, error := client.Chat(ctx, history, nil)
		cancel()

		if error != nil {
			fmt.Fprintln(os.Stderr, "error:", error)
			history = history[:len(history)-1]
			continue
		}

		history = append(history, reply)
		fmt.Fprintln(out, reply.Content)
	}
}

// handleCommand applies a slash command. It returns the history to use from now on
// and wehther the REPL should stop.
func handleCommand(line string, history []llm.Message, out io.Writer) ([]llm.Message, bool) {

	fields := strings.Fields(line)
	if len(fields) == 0 {
		return history, false
	}

	switch fields[0] {
	case "/exit", "/quit":
		return history, true
	case "/clear":
		fmt.Fprintln(out, "conversations cleared")
		return history[:1], false
	case "/help":
		fmt.Fprintln(out, "/clear	start a new conversation")
		fmt.Fprintln(out, "/help	show this help")
		fmt.Fprintln(out, "/exit	quit (also /quit)")
	default:
		fmt.Fprintf(out, "unknown command: %q (try /help)\n", fields[0])
	}
	return history, false
}
