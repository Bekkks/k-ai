-- Откат: восстанавливаем обычный UNIQUE индекс на phone
DROP INDEX IF EXISTS ix_pharmacies_phone_unique;

-- Восстанавливаем UNIQUE constraint (если нужно)
-- ALTER TABLE pharmacies ADD CONSTRAINT pharmacies_phone_key UNIQUE (phone);
