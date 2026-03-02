package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"k_ai-one/internal/domain"
)

// ChatRepository реализует app.ChatRepository поверх PostgreSQL.
type ChatRepository struct {
	pool *pgxpool.Pool
}

// NewChatRepository создаёт репозиторий истории чата.
func NewChatRepository(pool *pgxpool.Pool) *ChatRepository {
	return &ChatRepository{pool: pool}
}

// CreateThread создаёт новую сессию диалога.
func (r *ChatRepository) CreateThread(ctx context.Context, threadID string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO chat_threads (thread_id)
		VALUES ($1)
		ON CONFLICT (thread_id) DO NOTHING
	`, threadID)
	return err
}

// GetThreadMessages возвращает все сообщения сессии.
func (r *ChatRepository) GetThreadMessages(ctx context.Context, threadID string) ([]*domain.ChatMessage, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, thread_id, role, content, tool_call_id, tool_name, created_at
		FROM chat_messages
		WHERE thread_id = $1
		ORDER BY created_at ASC
	`, threadID)
	if err != nil {
		return nil, fmt.Errorf("get thread messages: %w", err)
	}
	defer rows.Close()
	
	var messages []*domain.ChatMessage
	for rows.Next() {
		msg := &domain.ChatMessage{}
		var toolCallID, toolName *string
		if err := rows.Scan(&msg.ID, &msg.ThreadID, &msg.Role, &msg.Content, &toolCallID, &toolName, &msg.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		if toolCallID != nil {
			msg.ToolCallID = *toolCallID
		}
		if toolName != nil {
			msg.ToolName = *toolName
		}
		messages = append(messages, msg)
	}
	return messages, rows.Err()
}

// SaveMessage сохраняет сообщение в сессии.
func (r *ChatRepository) SaveMessage(ctx context.Context, msg *domain.ChatMessage) error {
	var toolCallID, toolName interface{}
	if msg.ToolCallID != "" {
		toolCallID = msg.ToolCallID
	}
	if msg.ToolName != "" {
		toolName = msg.ToolName
	}
	
	_, err := r.pool.Exec(ctx, `
		INSERT INTO chat_messages (thread_id, role, content, tool_call_id, tool_name)
		VALUES ($1, $2, $3, $4, $5)
	`, msg.ThreadID, msg.Role, msg.Content, toolCallID, toolName)
	return err
}

// CleanupOldThreads удаляет диалоги старше 24 часов.
func (r *ChatRepository) CleanupOldThreads(ctx context.Context) (int, error) {
	var deletedCount int
	err := r.pool.QueryRow(ctx, `SELECT cleanup_old_chat_threads()`).Scan(&deletedCount)
	return deletedCount, err
}
