# AI-ассистент каталога товаров

Небольшой сервис на Go: ассистент с поиском товаров через OpenAI и векторную БД (PostgreSQL + pgvector).

## Настройка

1. Скопируйте `.env.example` в `.env` и заполните:
   - `OPENAI_API_KEY` — ключ OpenAI
   - `GPT_MODEL` — модель чата (по умолчанию `gpt-4o-mini`)
   - `ADDRESS` — адрес сервера (по умолчанию `:8080`)
   - `DATABASE_URL` — строка подключения к PostgreSQL (по умолчанию для docker-compose)

2. Запуск БД:
   ```bash
   docker compose up -d
   ```

3. Убедитесь, что установлен Go 1.24 (см. [SETUP-GO.md](SETUP-GO.md), если команда `go version` не найдена).

4. Запуск приложения (из **корня проекта**):
   ```bash
   go run ./cmd/server
   ```
   Или сборка: `go build -o k_ai-one.exe ./cmd/server`

5. **Веб-интерфейс для теста**: откройте в браузере [http://localhost:8080](http://localhost:8080). Там можно загрузить товары (JSON) и общаться с ассистентом для проверки поиска. Статика лежит в папке `frontend/`.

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
