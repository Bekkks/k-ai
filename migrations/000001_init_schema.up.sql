-- Расширение для векторного поиска
CREATE EXTENSION IF NOT EXISTS vector;

-- Таблица products (справочник товаров/препаратов)
CREATE TABLE products (
    id SERIAL PRIMARY KEY,
    name VARCHAR NOT NULL UNIQUE,
    embedding vector(1536)
);

-- Комментарии для таблицы products
COMMENT ON TABLE products IS 'Справочник товаров/препаратов';
COMMENT ON COLUMN products.id IS 'Уникальный идентификатор товара';
COMMENT ON COLUMN products.name IS 'Наименование товара (уникальное)';
COMMENT ON COLUMN products.embedding IS 'Векторное представление названия товара для семантического поиска';

-- Индекс на name (уже есть через UNIQUE, но явно указан для производительности)
CREATE INDEX IF NOT EXISTS ix_products_name ON products(name);

-- Индекс для векторного поиска по embedding
-- Используем оператор <=> (косинусное расстояние)
-- 
-- Важно: ivfflat требует наличия данных в таблице перед созданием индекса
-- для оптимальной производительности. Если таблица пустая, индекс будет создан,
-- но может потребоваться пересоздание после добавления данных.
--
-- Для небольших таблиц (< 10K записей) ivfflat достаточно эффективен.
-- Для больших таблиц рекомендуется использовать HNSW (см. ниже).
CREATE INDEX IF NOT EXISTS ix_products_embedding_cosine 
    ON products 
    USING ivfflat (embedding vector_cosine_ops)
    WITH (lists = 100);

-- Альтернативный индекс с HNSW (более быстрый для больших таблиц, но занимает больше места)
-- Раскомментируйте и удалите ivfflat индекс выше, если нужна лучшая производительность:
-- DROP INDEX IF EXISTS ix_products_embedding_cosine;
-- CREATE INDEX IF NOT EXISTS ix_products_embedding_hnsw 
--     ON products 
--     USING hnsw (embedding vector_cosine_ops)
--     WITH (m = 16, ef_construction = 64);

-- Таблица pharmacies (справочник аптек сети Salamat)
CREATE TABLE pharmacies (
    id SERIAL PRIMARY KEY,
    address VARCHAR NOT NULL UNIQUE,
    phone VARCHAR
);

-- Комментарии для таблицы pharmacies
COMMENT ON TABLE pharmacies IS 'Справочник аптек сети Salamat';
COMMENT ON COLUMN pharmacies.id IS 'Уникальный идентификатор аптеки';
COMMENT ON COLUMN pharmacies.address IS 'Адрес аптеки (уникальный)';
COMMENT ON COLUMN pharmacies.phone IS 'Номер телефона/WhatsApp аптеки (может быть NULL)';

-- Индекс на address (уже есть через UNIQUE)
CREATE INDEX IF NOT EXISTS ix_pharmacies_address ON pharmacies(address);

-- Частичный уникальный индекс на phone (только для не-NULL значений)
-- Это позволяет иметь несколько NULL значений, но уникальность для заполненных телефонов
CREATE UNIQUE INDEX IF NOT EXISTS ix_pharmacies_phone_unique 
    ON pharmacies(phone) 
    WHERE phone IS NOT NULL;

-- Таблица pharmacy_products (связь товаров с аптеками: наличие, цены и количество)
CREATE TABLE pharmacy_products (
    id SERIAL PRIMARY KEY,
    product_id INTEGER NOT NULL,
    pharmacy_id INTEGER NOT NULL,
    price INTEGER NOT NULL,
    qwt INTEGER NOT NULL DEFAULT 0,
    
    -- Внешние ключи
    CONSTRAINT fk_pharmacy_products_product 
        FOREIGN KEY (product_id) 
        REFERENCES products(id) 
        ON DELETE CASCADE,
    
    CONSTRAINT fk_pharmacy_products_pharmacy 
        FOREIGN KEY (pharmacy_id) 
        REFERENCES pharmacies(id) 
        ON DELETE CASCADE,
    
    -- Уникальное ограничение: один товар может быть только один раз в одной аптеке
    CONSTRAINT uix_product_pharmacy 
        UNIQUE (product_id, pharmacy_id),
    
    -- Проверка: количество не может быть отрицательным
    CONSTRAINT chk_pharmacy_products_qwt_positive 
        CHECK (qwt >= 0),
    
    -- Проверка: цена не может быть отрицательной
    CONSTRAINT chk_pharmacy_products_price_positive 
        CHECK (price >= 0)
);

-- Комментарии для таблицы pharmacy_products
COMMENT ON TABLE pharmacy_products IS 'Связь товаров с аптеками: наличие, цены и количество';
COMMENT ON COLUMN pharmacy_products.id IS 'Уникальный идентификатор записи';
COMMENT ON COLUMN pharmacy_products.product_id IS 'Ссылка на товар';
COMMENT ON COLUMN pharmacy_products.pharmacy_id IS 'Ссылка на аптеку';
COMMENT ON COLUMN pharmacy_products.price IS 'Цена товара в данной аптеке (в тенге)';
COMMENT ON COLUMN pharmacy_products.qwt IS 'Количество товара в наличии (qwt > 0 = в наличии, qwt = 0 = нет в наличии)';

-- Индексы для производительности
CREATE INDEX IF NOT EXISTS ix_pharmacy_products_product_id 
    ON pharmacy_products(product_id);

CREATE INDEX IF NOT EXISTS ix_pharmacy_products_pharmacy_id 
    ON pharmacy_products(pharmacy_id);

-- Составной индекс для быстрого поиска по товару и аптеке
CREATE INDEX IF NOT EXISTS ix_pharmacy_products_product_pharmacy 
    ON pharmacy_products(product_id, pharmacy_id);

-- Частичный индекс для быстрого поиска "в наличии" (qwt > 0)
-- Это ускорит запросы типа: "найти все аптеки, где товар есть в наличии"
CREATE INDEX IF NOT EXISTS ix_pharmacy_products_in_stock 
    ON pharmacy_products(product_id, pharmacy_id) 
    WHERE qwt > 0;
