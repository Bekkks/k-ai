-- Удаление триггера и функции
DROP TRIGGER IF EXISTS trigger_update_chat_thread_updated_at ON chat_messages;
DROP FUNCTION IF EXISTS update_chat_thread_updated_at();

-- Удаление функции очистки
DROP FUNCTION IF EXISTS cleanup_old_chat_threads();

-- Удаление таблиц в обратном порядке
DROP TABLE IF EXISTS chat_messages CASCADE;
DROP TABLE IF EXISTS chat_threads CASCADE;
