# Wallet API

[![CI](https://github.com/kensh911/wallet-api/actions/workflows/ci.yml/badge.svg)](https://github.com/kensh911/wallet-api/actions/workflows/ci.yml)

REST API для управления электронными кошельками: создание кошельков, пополнение, списание, переводы между кошельками и просмотр истории операций.

**Стек:** Go 1.26 (`net/http`, `log/slog`), PostgreSQL 17 (`pgx/v5`), Docker, GitHub Actions, OpenAPI 3 / Swagger UI.

## Архитектура

Clean Architecture: транспортный слой, бизнес-логика и хранение данных разделены, зависимости направлены внутрь.

```
cmd/server             точка входа: конфигурация, graceful shutdown, выбор хранилища
api/                   OpenAPI-спецификация (встраивается в бинарник)
internal/domain        доменные модели и ошибки
internal/service       бизнес-логика: валидация, правила операций, пагинация
internal/repository    интерфейс WalletRepository и две реализации:
                         postgres.go  PostgreSQL + встроенные SQL-миграции
                         memory.go    in-memory (для локального запуска и тестов)
internal/handler       HTTP-хендлеры, DTO, middleware (request id, логирование, recover), health-checks
internal/idgen         генерация UUID v4
```

Хранилище спрятано за интерфейсом `WalletRepository`, поэтому сервис и хендлеры не знают, работают они с PostgreSQL или с памятью. Обе реализации проходят один и тот же набор контрактных тестов.

### Деньги и консистентность

- Суммы хранятся в `BIGINT` в минимальных единицах валюты (копейках/центах), без `float`.
- Каждая операция пишется в журнал `operations` (тип, знаковая сумма, баланс после операции, контрагент) в **той же транзакции**, что и изменение баланса.
- **Пополнение/списание** — один условный `UPDATE ... SET balance = balance + $2 WHERE id = $1 AND balance + $2 >= 0`. Конкурентные списания встают в очередь на блокировке строки, и каждое заново проверяет баланс, поэтому уйти в минус невозможно.
- **Перевод** — одна транзакция с `SELECT ... FOR UPDATE` обеих строк **в фиксированном порядке (по id)**. Это исключает дедлоки при встречных переводах A→B и B→A.
- `CHECK (balance >= 0)` на уровне БД — последняя линия защиты.
- В in-memory реализации те же гарантии даёт мьютекс.

Корректность под нагрузкой проверяется тестами: 50 параллельных списаний с баланса, которого хватает ровно на 10, и 100 параллельных встречных переводов (сумма денег сохраняется, дедлоков нет). Тесты запускаются с `-race`.

### Эксплуатация

- Graceful shutdown по `SIGINT`/`SIGTERM`: сервер дожидается завершения текущих запросов.
- Структурированные JSON-логи (`log/slog`) с `X-Request-ID` на каждый запрос.
- `GET /healthz` — liveness, `GET /readyz` — readiness (пингует PostgreSQL).
- Внутренние ошибки (например, SQL) пишутся в лог, клиенту отдаётся только `internal server error`.
- Миграции применяются при старте под `pg_advisory_xact_lock`, так что несколько реплик могут стартовать одновременно.
- Ограничения: размер тела запроса — 1 МБ, неизвестные поля в JSON отклоняются, таймауты HTTP-сервера.

## Запуск

### Docker Compose (PostgreSQL + сервис)

```bash
docker compose up --build
```

API будет доступно на `http://localhost:8080`, Swagger UI — на `http://localhost:8080/swagger/`.

### Локально

```bash
# с PostgreSQL
docker compose up -d postgres
DATABASE_URL="postgres://wallet:wallet@localhost:5432/wallet?sslmode=disable" go run ./cmd/server

# без БД (in-memory, данные теряются при перезапуске)
go run ./cmd/server
```

| Переменная     | По умолчанию | Описание                                                 |
|----------------|--------------|----------------------------------------------------------|
| `PORT`         | `8080`       | порт HTTP-сервера                                        |
| `DATABASE_URL` | —            | строка подключения к PostgreSQL; не задана → in-memory   |

## Тесты

```bash
# unit-тесты + хендлеры (httptest) + контрактные тесты in-memory репозитория
go test ./... -race -cover

# то же + контрактные тесты на живом PostgreSQL
docker compose up -d postgres
TEST_DATABASE_URL="postgres://wallet:wallet@localhost:5432/wallet?sslmode=disable" go test ./... -race -count=1
```

Или через `make test` / `make test-integration`. В CI (GitHub Actions) прогоняются `gofmt`, `go vet`, все тесты с `-race` на PostgreSQL в service-контейнере и сборка Docker-образа.

## API

Полная спецификация: [`api/openapi.yaml`](api/openapi.yaml) (также отдаётся сервером на `/swagger/openapi.yaml`).

| Метод | Путь                                   | Описание                     |
|-------|----------------------------------------|------------------------------|
| POST  | `/api/v1/wallets`                      | создать кошелёк              |
| GET   | `/api/v1/wallets`                      | список кошельков             |
| GET   | `/api/v1/wallets/{id}`                 | получить кошелёк             |
| POST  | `/api/v1/wallets/{id}/deposit`         | пополнить                    |
| POST  | `/api/v1/wallets/{id}/withdraw`        | списать                      |
| GET   | `/api/v1/wallets/{id}/history`         | история (`?limit=&offset=`)  |
| POST  | `/api/v1/transfers`                    | перевод между кошельками     |

Коды ответов: `400` — некорректный запрос, `404` — кошелёк не найден, `422` — нарушено бизнес-правило (сумма ≤ 0, недостаточно средств, перевод самому себе).

### Примеры

```bash
# создать кошелёк
curl -X POST localhost:8080/api/v1/wallets \
  -H "Content-Type: application/json" \
  -d '{"owner": "alice"}'

# пополнить баланс
curl -X POST localhost:8080/api/v1/wallets/{id}/deposit \
  -H "Content-Type: application/json" \
  -d '{"amount": 1000}'

# списать средства
curl -X POST localhost:8080/api/v1/wallets/{id}/withdraw \
  -H "Content-Type: application/json" \
  -d '{"amount": 300}'

# перевод
curl -X POST localhost:8080/api/v1/transfers \
  -H "Content-Type: application/json" \
  -d '{"from_wallet_id": "id1", "to_wallet_id": "id2", "amount": 500}'

# история операций, вторая страница по 20 записей
curl "localhost:8080/api/v1/wallets/{id}/history?limit=20&offset=20"
```

Пример записи истории:

```json
{
  "id": "b655f51c-7727-42a0-919e-c0b22151768c",
  "wallet_id": "0465b5ef-0ce1-4659-bfad-a0037394cb87",
  "type": "TRANSFER_OUT",
  "amount": -400,
  "balance_after": 600,
  "related_wallet": "d8d11a7f-7439-4254-b0b3-af80ecbef9ca",
  "created_at": "2026-12-02T14:23:51.724491Z"
}
```

## Возможные дальнейшие шаги

- Идемпотентность операций через заголовок `Idempotency-Key`
- Аутентификация и авторизация владельцев кошельков
- Метрики и трейсинг (Prometheus, OpenTelemetry)
- Мультивалютные кошельки
