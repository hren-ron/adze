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

	model := flag.String("model", env("ADZE_MODEL", "qwen3:8b"), "...")

	apiKey := flag.String("key", env("ADZE_API_KEY", ""), "...")

	timeout := flag.Duration("timeout", 5*time.Minute, "...")

	flag.Parse()

	// 2. build the client
	client := llm.New(*baseURL, *apiKey, *model)

	// 2. read question
	question := strings.Join(flag.Args(), " ")
	if strings.TrimSpace(question) == "" {
		runREPL(client, os.Stdout, *timeout)
		os.Exit(2)
	}

	if err := askOnce(client, question, *timeout); err != nil {
		fmt.Fprintln(os.Stderr, "errpr: ", err)
		os.Exit(1)
	}
}

func askOnce(client *llm.Client, question string, timeout time.Duration) error {
	// send with a timeout
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	reply, err := client.Chat(ctx, []llm.Message{
		{Role: "user", Content: question},
	}, nil)
	if err != nil {
		return err
	}
	fmt.Println(reply.Content)
	return nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
