-- Исправление индекса для phone: убираем UNIQUE ограничение и создаем частичный индекс
-- Это позволяет иметь несколько NULL значений, но сохраняет уникальность для заполненных телефонов

-- Удаляем старое ограничение UNIQUE на phone (если оно было создано как constraint)
DO $$ 
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'pharmacies_phone_key'
    ) THEN
        ALTER TABLE pharmacies DROP CONSTRAINT pharmacies_phone_key;
    END IF;
END $$;

-- Удаляем старый индекс, если он существует
DROP INDEX IF EXISTS ix_pharmacies_phone_unique;

-- Создаем частичный уникальный индекс на phone (только для не-NULL значений)
CREATE UNIQUE INDEX IF NOT EXISTS ix_pharmacies_phone_unique 
    ON pharmacies(phone) 
    WHERE phone IS NOT NULL;
