package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/ioutil"
	"net/http"
	"strings"
)

// Client holds everything needed to reach a model server
type Client struct {
	BaseUrl     string
	APIKey      string
	Model       string
	Temperature float64
	HTTP        *http.Client
}

// New builds a Client and normalises the base URL
func New(baseURL, apiKey, model string) *Client {
	return &Client{
		BaseUrl:     strings.TrimRight(baseURL, "/"),
		APIKey:      apiKey,
		Model:       model,
		Temperature: 0.2,
		HTTP:        &http.Client{},
	}
}

// Chat sends the conversation and optional tool definitions and returns the assistant's reply.
func (c *Client) Chat(ctx context.Context, msgs []Message, tools []Tool) (Message, error) {
	body, err := json.Marshal(chatRequest{
		Model:       c.Model,
		Messages:    msgs,
		Temperature: c.Temperature,
		Tools:       tools,
	})
	if err != nil {
		return Message{}, fmt.Errorf("encode request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.BaseUrl+"/chat/completions",
		bytes.NewReader(body))

	if err != nil {
		return Message{}, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.APIKey))
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Message{}, fmt.Errorf("request model: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		detail, _ := ioutil.ReadAll(io.LimitReader(resp.Body, 4096))
		return Message{}, fmt.Errorf("model returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(detail)))
	}

	var out chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return Message{}, fmt.Errorf("decode response: %w", err)
	}

	if len(out.Choices) == 0 {
		return Message{}, errors.New("model returned empty response")
	}

	msg := out.Choices[0].Message

	if msg.Role == "" {
		msg.Role = "assistant"
	}
	return msg, nil

}
