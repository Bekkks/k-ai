-- Таблица chat_threads (сессии диалогов)
CREATE TABLE chat_threads (
    thread_id VARCHAR(36) PRIMARY KEY,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Комментарии для таблицы chat_threads
COMMENT ON TABLE chat_threads IS 'Сессии диалогов с ассистентом';
COMMENT ON COLUMN chat_threads.thread_id IS 'Уникальный идентификатор сессии диалога';
COMMENT ON COLUMN chat_threads.created_at IS 'Время создания сессии';
COMMENT ON COLUMN chat_threads.updated_at IS 'Время последнего обновления сессии';

-- Индекс для быстрого поиска по времени создания (для очистки старых диалогов)
CREATE INDEX IF NOT EXISTS ix_chat_threads_created_at ON chat_threads(created_at);

-- Таблица chat_messages (сообщения в диалогах)
CREATE TABLE chat_messages (
    id SERIAL PRIMARY KEY,
    thread_id VARCHAR(36) NOT NULL,
    role VARCHAR(20) NOT NULL, -- 'system', 'user', 'assistant', 'tool'
    content TEXT NOT NULL,
    tool_call_id VARCHAR(255), -- для tool calls
    tool_name VARCHAR(100), -- для tool calls
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    CONSTRAINT fk_chat_messages_thread 
        FOREIGN KEY (thread_id) 
        REFERENCES chat_threads(thread_id) 
        ON DELETE CASCADE,
    
    CONSTRAINT chk_chat_messages_role 
        CHECK (role IN ('system', 'user', 'assistant', 'tool'))
);

-- Комментарии для таблицы chat_messages
COMMENT ON TABLE chat_messages IS 'Сообщения в диалогах с ассистентом';
COMMENT ON COLUMN chat_messages.thread_id IS 'Ссылка на сессию диалога';
COMMENT ON COLUMN chat_messages.role IS 'Роль отправителя: system, user, assistant, tool';
COMMENT ON COLUMN chat_messages.content IS 'Содержимое сообщения';
COMMENT ON COLUMN chat_messages.tool_call_id IS 'ID tool call (для tool messages)';
COMMENT ON COLUMN chat_messages.tool_name IS 'Название инструмента (для tool messages)';

-- Индексы для производительности
CREATE INDEX IF NOT EXISTS ix_chat_messages_thread_id ON chat_messages(thread_id);
CREATE INDEX IF NOT EXISTS ix_chat_messages_created_at ON chat_messages(created_at);

-- Функция для автоматического обновления updated_at в chat_threads
CREATE OR REPLACE FUNCTION update_chat_thread_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    UPDATE chat_threads SET updated_at = NOW() WHERE thread_id = NEW.thread_id;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Триггер для автоматического обновления updated_at при добавлении сообщения
CREATE TRIGGER trigger_update_chat_thread_updated_at
    AFTER INSERT ON chat_messages
    FOR EACH ROW
    EXECUTE FUNCTION update_chat_thread_updated_at();

-- Функция для очистки старых диалогов (старше 24 часов)
CREATE OR REPLACE FUNCTION cleanup_old_chat_threads()
RETURNS INTEGER AS $$
DECLARE
    deleted_count INTEGER;
BEGIN
    DELETE FROM chat_threads 
    WHERE updated_at < NOW() - INTERVAL '24 hours';
    
    GET DIAGNOSTICS deleted_count = ROW_COUNT;
    RETURN deleted_count;
END;
$$ LANGUAGE plpgsql;

-- Комментарий для функции очистки
COMMENT ON FUNCTION cleanup_old_chat_threads() IS 'Удаляет диалоги, которые не обновлялись более 24 часов';
