-- Удаление таблиц в обратном порядке (сначала зависимые, потом основные)
-- CASCADE автоматически удалит все индексы, ограничения и зависимости
DROP TABLE IF EXISTS pharmacy_products CASCADE;
DROP TABLE IF EXISTS pharmacies CASCADE;
DROP TABLE IF EXISTS products CASCADE;

-- Удаление расширения vector (опционально, может использоваться другими БД)
-- Раскомментируйте, если нужно полностью удалить расширение:
-- DROP EXTENSION IF EXISTS vector CASCADE;
