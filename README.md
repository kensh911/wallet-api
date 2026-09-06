# Wallet API

REST API для управления электронными кошельками: создание кошельков, пополнение, списание, переводы между кошельками и просмотр истории операций.

## Архитектура

Проект построен по слоистой архитектуре, разделяющей транспортный, бизнес- и уровень хранения данных:

```
cmd/server        точка входа, поднятие HTTP-сервера
internal/domain   доменные модели и ошибки
internal/repository  слой хранения (интерфейс WalletRepository + in-memory реализация)
internal/service  бизнес-логика: валидация, транзакции, переводы
internal/handler  HTTP-хендлеры и DTO
internal/idgen    генерация уникальных идентификаторов
```

Слой репозитория спрятан за интерфейсом `WalletRepository`, поэтому in-memory реализацию можно заменить на PostgreSQL или любое другое хранилище без изменения бизнес-логики и хендлеров.

Все операции над балансом (списание и перевод) выполняются под мьютексом внутри репозитория, что исключает гонки при конкурентных запросах к одному кошельку.

## Запуск

```bash
go mod tidy
go run ./cmd/server
```

Сервер поднимется на `:8080` (порт можно переопределить переменной окружения `PORT`).

## Тесты

```bash
go test ./... -v -race -cover
```

## Docker

```bash
docker build -t wallet-api .
docker run -p 8080:8080 wallet-api
```

## API

### Создать кошелёк
```bash
curl -X POST localhost:8080/api/v1/wallets \
  -H "Content-Type: application/json" \
  -d '{"owner": "alice"}'
```

### Получить кошелёк
```bash
curl localhost:8080/api/v1/wallets/{id}
```

### Список кошельков
```bash
curl localhost:8080/api/v1/wallets
```

### Пополнить баланс
```bash
curl -X POST localhost:8080/api/v1/wallets/{id}/deposit \
  -H "Content-Type: application/json" \
  -d '{"amount": 1000}'
```

### Списать средства
```bash
curl -X POST localhost:8080/api/v1/wallets/{id}/withdraw \
  -H "Content-Type: application/json" \
  -d '{"amount": 300}'
```

### Перевод между кошельками
```bash
curl -X POST localhost:8080/api/v1/transfers \
  -H "Content-Type: application/json" \
  -d '{"from_wallet_id": "id1", "to_wallet_id": "id2", "amount": 500}'
```

### История операций по кошельку
```bash
curl localhost:8080/api/v1/wallets/{id}/history
```

## Возможные дальнейшие шаги

- Персистентное хранилище на PostgreSQL с реализацией того же интерфейса `WalletRepository`
- Аутентификация и авторизация владельцев кошельков
- Идемпотентность операций через idempotency key
- OpenAPI-спецификация и генерация клиента
- Метрики и трейсинг (Prometheus, OpenTelemetry)