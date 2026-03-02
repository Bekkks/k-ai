# Build stage
FROM golang:1.24-alpine AS builder

WORKDIR /app

# Копируем go.mod и go.sum для кэширования зависимостей
COPY go.mod go.sum ./
RUN go mod download

# Копируем весь код
COPY . .

# Собираем приложение
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/server ./cmd/server

# Runtime stage
FROM alpine:latest

RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app

# Копируем бинарник из builder
COPY --from=builder /app/server .

# Копируем миграции
COPY --from=builder /app/migrations ./migrations

# Копируем frontend (если нужен)
COPY --from=builder /app/frontend ./frontend

# Открываем порт
EXPOSE 8080

# Запускаем сервер
CMD ["./server"]
