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

	fmt.Fprintf(out, "adze - model %s - Ctrl-D to quit\n", client.Model)

	for {
		fmt.Fprint(out, "\n>")
		if !sc.Scan() { // false means end of input(Ctrl-D) or read error
			fmt.Fprintln(out)
			return
		}

		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}

		history = append(history, llm.Message{Role: "user", Content: line})

		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		reply, error := client.Chat(ctx, history)
		cancel()

		if error != nil {
			fmt.Fprintln(os.Stderr, "error:", error)
			continue
		}

		history = append(history, reply)
		fmt.Fprintln(out, reply.Content)
	}
}
