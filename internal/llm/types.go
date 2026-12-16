package llm

// Message is one entry in the conversation history. The omitempty tag leaves
// tool fields out of the JSON for ordinary text messages.
//
// Role decides which of the other fields matter:
//
// "system"	instructions for the model, content only
// "user"	the human's message, content only
// "assistant"	the model's reply; it may carry ToolCalls instead of text
// "tool"	the result of one tool call, ToolCallID names the call it answers
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

// ToolCall is a model request to run a function. The result uses this same ID.
type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"` // always "function"
	Function FunctionCall `json:"function"`
}

// FunctionCall keeps arguments as JSON text, as required by the wire protocol.
// FunctionCall is the name and arguments of the function the model wants.
type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// Tool describes a callable tool to the model.
// It is one element of the "tools" field of a request.
type Tool struct {
	Type     string      `json:"type"` // always "function"
	Function FunctionDef `json:"function"`
}

// FunctionDef holds the tool description and its JSON Schema.
type FunctionDef struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Parameters  any    `json:"parameters"`
}

// chatRequest is the request body. It is unexported: an internal detail
type chatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature float64   `json:"temperature"`
	Stream      bool      `json:"stream"`
	Tools       []Tool    `json:"tools,omitempty"`
}

// chatResponse only declares the fields we need: choices[0].message
type chatResponse struct {
	Choices []struct {
		Message      Message `json:"message"`
		FinishReason string  `json:"finish_reason"`
	} `json:"choices"`
}
