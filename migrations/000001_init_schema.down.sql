-- Откат миграции: удаление всех таблиц и функций

DROP TRIGGER IF EXISTS trigger_update_chat_thread_updated_at ON chat_messages;
DROP FUNCTION IF EXISTS update_chat_thread_updated_at();

DROP TABLE IF EXISTS chat_messages CASCADE;
DROP TABLE IF EXISTS chat_threads CASCADE;
DROP TABLE IF EXISTS orders CASCADE;
DROP TABLE IF EXISTS products CASCADE;

DROP EXTENSION IF EXISTS vector;
