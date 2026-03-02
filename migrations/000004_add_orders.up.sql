-- Таблица orders (заказы клиентов)
CREATE TABLE orders (
    id SERIAL PRIMARY KEY,
    customer_name VARCHAR(255) NOT NULL,
    customer_phone VARCHAR(50) NOT NULL,
    payment_method VARCHAR(20) NOT NULL, -- 'каспи' или 'наличные'
    delivery_address VARCHAR(500) NOT NULL, -- может быть 'Самовывоз'
    pharmacy_address VARCHAR(255) NOT NULL,
    pharmacy_phone VARCHAR(50),
    total_amount INTEGER NOT NULL, -- сумма в тенге
    items TEXT NOT NULL, -- JSON строка со списком товаров
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Комментарии для таблицы orders
COMMENT ON TABLE orders IS 'Заказы клиентов';
COMMENT ON COLUMN orders.id IS 'Уникальный идентификатор заказа';
COMMENT ON COLUMN orders.customer_name IS 'Имя клиента';
COMMENT ON COLUMN orders.customer_phone IS 'Номер телефона клиента';
COMMENT ON COLUMN orders.payment_method IS 'Метод оплаты: каспи или наличные';
COMMENT ON COLUMN orders.delivery_address IS 'Адрес доставки (может быть "Самовывоз")';
COMMENT ON COLUMN orders.pharmacy_address IS 'Адрес аптеки, из которой заказ';
COMMENT ON COLUMN orders.pharmacy_phone IS 'Телефон аптеки';
COMMENT ON COLUMN orders.total_amount IS 'Общая сумма заказа в тенге';
COMMENT ON COLUMN orders.items IS 'JSON строка со списком товаров: [{"product_name": "...", "price": 100, "quantity": 1}]';
COMMENT ON COLUMN orders.created_at IS 'Время создания заказа';

-- Индексы для производительности
CREATE INDEX IF NOT EXISTS ix_orders_created_at ON orders(created_at);
CREATE INDEX IF NOT EXISTS ix_orders_customer_phone ON orders(customer_phone);
CREATE INDEX IF NOT EXISTS ix_orders_pharmacy_address ON orders(pharmacy_address);

-- Проверка метода оплаты
ALTER TABLE orders ADD CONSTRAINT chk_orders_payment_method 
    CHECK (payment_method IN ('каспи', 'наличные'));

-- Проверка суммы заказа
ALTER TABLE orders ADD CONSTRAINT chk_orders_total_amount_positive 
    CHECK (total_amount >= 0);
