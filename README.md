# AI-ассистент каталога товаров

Небольшой сервис на Go: ассистент с поиском товаров через OpenAI и векторную БД (PostgreSQL + pgvector).

## Документация

- **[INTEGRATION_1C.md](INTEGRATION_1C.md)** — Подробная документация по интеграции с 1С (добавление товаров, аптек, обновление телефонов, создание заказов)
- **[documentation_for_go.md](documentation_for_go.md)** — Техническая документация API endpoints

## Настройка

### Запуск через Docker Compose (рекомендуется)

1. Скопируйте `.env.example` в `.env` и заполните:
   ```bash
   cp .env.example .env
   ```
   Отредактируйте `.env` и укажите ваш `OPENAI_API_KEY`.

2. Запуск всех сервисов (БД + сервер):
   ```bash
   docker compose up -d
   ```
   
   Это запустит:
   - PostgreSQL с pgvector на порту 5432
   - Go-сервер на порту 8080
   - Автоматически выполнит миграции БД

3. Проверка работы:
   - Откройте [http://localhost:8080](http://localhost:8080) в браузере
   - API доступен на [http://localhost:8080/api/v1/ask_llm](http://localhost:8080/api/v1/ask_llm)

4. Просмотр логов:
   ```bash
   docker compose logs -f server
   ```

5. Остановка:
   ```bash
   docker compose down
   ```

### Локальный запуск (без Docker)

1. Скопируйте `.env.example` в `.env` и заполните `OPENAI_API_KEY`.

2. Запуск БД:
   ```bash
   docker compose up -d postgres
   ```

3. Убедитесь, что установлен Go 1.24+.

4. Запуск приложения:
   ```bash
   go run ./cmd/server
   ```
   Или сборка: `go build -o server ./cmd/server && ./server`

5. **Веб-интерфейс**: откройте [http://localhost:8080](http://localhost:8080)

## Структура проекта (Clean Architecture)

- **cmd/server** — точка входа, сборка зависимостей (wiring).
- **internal/domain** — сущности (Product), без внешних зависимостей.
- **internal/app** — слой приложения: порты (интерфейсы репозитория, эмбеддера, чата) и сценарии использования (AddProducts, Chat).
- **internal/delivery/http** — HTTP-обработчики и роутер (адаптер входа).
- **internal/repository/postgres** — реализация хранилища товаров (pgvector).
- **internal/gateway/openai** — реализация эмбеддингов и чата через OpenAI (адаптеры выхода).
- **config** — загрузка конфигурации из .env.

Зависимости направлены внутрь: domain ← app ← delivery/repository/gateway. Масштабирование: новые use case в app, новые транспорты в delivery, замена БД/LLM через другие реализации портов.

## API

### POST /products

Добавление товаров. Тело запроса:

```json
{
  "products": [
    {
      "id": "1",
      "name": "Телефон Samsung Galaxy A54",
      "characteristics": "6.4\", 128 ГБ",
      "price": 34990,
      "availability": 5
    }
  ]
}
```

Обязательные поля: `id`, `name`, `price`, `availability`. Поле `characteristics` необязательно.

### POST /chat

Диалог с ассистентом. Тело запроса:

```json
{
  "message": "Есть ли телефоны Samsung?"
}
```

Ответ:

```json
{
  "reply": "Вот подходящие товары: ..."
}
```

Ассистент вызывает инструмент поиска по векторной базе и возвращает найденные товары.
# k-ai
