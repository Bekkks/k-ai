-- Расширение для векторного поиска
CREATE EXTENSION IF NOT EXISTS vector;

-- Таблица products (справочник товаров)
CREATE TABLE products (
    id SERIAL PRIMARY KEY,
    product_id VARCHAR UNIQUE,  -- внешний ID из 1С
    name VARCHAR NOT NULL,
    description TEXT,
    qwt INTEGER NOT NULL DEFAULT 0,
    price INTEGER DEFAULT 0,
    embedding vector(1536),
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

-- Комментарии для таблицы products
COMMENT ON TABLE products IS 'Справочник товаров';
COMMENT ON COLUMN products.id IS 'Уникальный идентификатор товара';
COMMENT ON COLUMN products.product_id IS 'Внешний идентификатор товара (из 1С)';
COMMENT ON COLUMN products.name IS 'Наименование товара';
COMMENT ON COLUMN products.description IS 'Описание товара';
COMMENT ON COLUMN products.qwt IS 'Количество товара в наличии';
COMMENT ON COLUMN products.price IS 'Цена товара (в тенге)';
COMMENT ON COLUMN products.embedding IS 'Векторное представление для семантического поиска';

-- Индексы для products
CREATE INDEX IF NOT EXISTS ix_products_product_id ON products(product_id) WHERE product_id IS NOT NULL;

-- Частичный уникальный индекс на name только для товаров без product_id
-- Это позволяет иметь уникальность по product_id, а если product_id нет - по name
CREATE UNIQUE INDEX IF NOT EXISTS ix_products_name_unique 
    ON products(name) 
    WHERE product_id IS NULL;

CREATE INDEX IF NOT EXISTS ix_products_qwt ON products(qwt) WHERE qwt > 0;

-- Индекс для векторного поиска по embedding
CREATE INDEX IF NOT EXISTS ix_products_embedding_cosine 
    ON products 
    USING ivfflat (embedding vector_cosine_ops)
    WITH (lists = 100);

-- Таблица orders (заказы клиентов)
CREATE TABLE orders (
    id SERIAL PRIMARY KEY,
    customer_name VARCHAR(255) NOT NULL,
    customer_phone VARCHAR(50) NOT NULL,
    delivery_address VARCHAR(500) NOT NULL,
    total_amount INTEGER NOT NULL,
    items TEXT NOT NULL,  -- JSON строка со списком товаров
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Комментарии для таблицы orders
COMMENT ON TABLE orders IS 'Заказы клиентов';
COMMENT ON COLUMN orders.id IS 'Уникальный идентификатор заказа';
COMMENT ON COLUMN orders.customer_name IS 'Имя клиента';
COMMENT ON COLUMN orders.customer_phone IS 'Номер телефона клиента';
COMMENT ON COLUMN orders.delivery_address IS 'Адрес доставки';
COMMENT ON COLUMN orders.total_amount IS 'Общая сумма заказа в тенге';
COMMENT ON COLUMN orders.items IS 'JSON строка со списком товаров: [{"product_name": "...", "price": 100, "quantity": 1}]';
COMMENT ON COLUMN orders.created_at IS 'Время создания заказа';

-- Индексы для orders
CREATE INDEX IF NOT EXISTS ix_orders_created_at ON orders(created_at);
CREATE INDEX IF NOT EXISTS ix_orders_customer_phone ON orders(customer_phone);

-- Проверка суммы заказа
ALTER TABLE orders ADD CONSTRAINT chk_orders_total_amount_positive 
    CHECK (total_amount >= 0);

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

-- Индексы для chat_messages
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
