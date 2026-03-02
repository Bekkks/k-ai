package domain

import "time"

// ChatThread — сессия диалога с ассистентом.
type ChatThread struct {
	ThreadID  string    `json:"thread_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ChatMessage — сообщение в диалоге.
type ChatMessage struct {
	ID         int       `json:"id"`
	ThreadID   string    `json:"thread_id"`
	Role       string    `json:"role"` // system, user, assistant, tool
	Content    string    `json:"content"`
	ToolCallID string    `json:"tool_call_id,omitempty"`
	ToolName   string    `json:"tool_name,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}
