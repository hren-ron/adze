package main

import (
	"adze/internal/llm"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

func main() {

	// 1. read options
	baseURL := flag.String("url", env("ADZE_BASE_URL", "http://localhost:11434/v1"), "...")

	model := flag.String("m", env("ADZE_MODEL", "qwen3:8b"), "...")

	apiKey := flag.String("key", env("ADZE_API_KEY", ""), "...")

	timeout := flag.Duration("timeout", 5*time.Minute, "...")

	flag.Parse()

	// 2. read question
	question := strings.Join(flag.Args(), " ")
	if strings.TrimSpace(question) == "" {
		fmt.Fprintln(os.Stderr, "usage: adze [options] <question>")
		flag.PrintDefaults()
		os.Exit(2)
	}

	// 3. build the client
	client := llm.New(*baseURL, *apiKey, *model)

	// 4. send with a timeout
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	reply, err := client.Chat(ctx, []llm.Message{{Role: "user", Content: question}})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: ", err)
		os.Exit(1)
	}

	// 5. print the answer
	fmt.Println(reply.Content)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
