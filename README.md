# LibKey

Микросервисная цифровая библиотека: книга выдаётся читателю только при активной подписке («ключе») на её категорию. Подписка оформляется на категорию и срок (например, «Классика» на 30 дней).

Индивидуальный проект на Go: 2 микросервиса, gRPC (синхронно), Kafka (асинхронно), PostgreSQL, Redis, REST + Swagger, Docker Compose, unit-тесты.

## Архитектура

```
Клиент (curl / Swagger UI)
   │ REST :8080  (X-User-ID)
   ▼
library-service ──gRPC CheckAccess / CreateSubscription / GetStats──▶ subscription-service
   │  PostgreSQL library                                                │  PostgreSQL subscriptions
   │                                                                    │  Redis: access:{user}:{category}
   └── Kafka producer ──▶ topic book.read ──▶ Kafka consumer (subscription-service)
                                              └─▶ таблица category_reads
```

| Сервис | Что делает | Хранилище |
|---|---|---|
| **library-service** | Каталог книг и категорий; пользовательский REST API + Swagger; синхронно спрашивает subscription-service по gRPC; после успешной выдачи асинхронно шлёт событие в Kafka | PostgreSQL `library` |
| **subscription-service** | Подписки и проверка доступа; Redis-кэш активных ключей; Kafka consumer — считает прочтения по категориям | PostgreSQL `subscriptions` + Redis |

### Поток «прочитать книгу»

1. Клиент: `POST /api/v1/books/1/read`, заголовок `X-User-ID: 42`.
2. `library-service` находит книгу в своей БД, узнаёт категорию (`classic`).
3. **Синхронно, gRPC**: `subscription-service.CheckAccess(user_id=42, category_id=classic)`.
   - Redis `access:42:classic` → при промахе PostgreSQL → ответ `allowed: true/false`.
4. Нет ключа → `403 access_denied` (событие не отправляется).
5. Есть ключ → `200` с данными книги; **асинхронно** событие `book.read` уходит в Kafka.
6. `subscription-service` читает `book.read` и увеличивает счётчик `category_reads` (идемпотентно по `event_id`).
7. `GET /api/v1/stats/categories` на `library-service` (через gRPC `GetStats`) показывает выросший счётчик.

## Стек

- Go 1.25, chi, gRPC + protobuf (`api/access.proto`), pgx v5, go-redis v9, segmentio/kafka-go, swaggo/http-swagger.
- PostgreSQL 16, Redis 7, Apache Kafka 3.9 (KRaft, без ZooKeeper).
- Docker Compose: `postgres-library`, `postgres-subscriptions`, `redis`, `kafka`, `kafka-init`, `library-service`, `subscription-service`, а также `dev` (профиль `tools` — контейнер с Go и protoc для команд разработки).

## Быстрый старт (Docker)

Требуется Docker Desktop (Linux containers).

```powershell
git clone https://github.com/p0m1dorka2004/Libkey.git
cd Libkey
docker compose up -d --build
```

При старте:
- `kafka-init` создаёт топик `book.read` и завершается;
- `subscription-service` поднимает gRPC-сервер `:50051` и Kafka-consumer;
- `library-service` поднимает REST API `:8080`;
- сервисы стартуют после healthcheck'ов PostgreSQL, Redis и Kafka.

Проверка:
- Swagger UI: http://localhost:8080/docs
- OpenAPI JSON: http://localhost:8080/swagger.json
- healthz: http://localhost:8080/healthz

Остановка:

```powershell
docker compose down
```

Полный сброс (с удалением данных PostgreSQL и Kafka):

```powershell
docker compose down -v
docker compose up -d --build
```

## API

REST — только на `library-service` (`:8080`):

| Метод | Путь | Назначение | Ответы |
|---|---|---|---|
| `GET` | `/healthz` | Живость | `200` |
| `GET` | `/api/v1/books/{id}` | Книга (id, title, author, category_id, category_name) | `200`, `404` |
| `POST` | `/api/v1/subscriptions` | Оформить подписку `{user_id, category_id, days}` | `201`, `400` |
| `POST` | `/api/v1/books/{id}/read` | Прочитать книгу (`X-User-ID`) | `200`, `403`, `404`, `503` |
| `GET` | `/api/v1/stats/categories` | Счётчики прочтений по категориям | `200` |
| `GET` | `/swagger.json`, `/docs` | OpenAPI-спецификация и Swagger UI | `200` |

gRPC — `api/access.proto`, сервис `SubscriptionService`: `CheckAccess`, `CreateSubscription`, `GetStats`.

## Сценарий демонстрации

В отдельном окне можно смотреть логи:

```powershell
docker compose logs -f subscription-service
```

Запросы (PowerShell):

```powershell
# 1. Чтение без подписки -> 403 access_denied
curl.exe -s -i -X POST http://localhost:8080/api/v1/books/1/read -H "X-User-ID: 42"

# 2. Оформляем подписку на classic на 30 дней -> 201
curl.exe -s -i -X POST http://localhost:8080/api/v1/subscriptions -H "Content-Type: application/json" -d '{\"user_id\":\"42\",\"category_id\":\"classic\",\"days\":30}'

# 3. Читаем книгу -> 200, в логах cache miss -> consumed book.read
curl.exe -s -i -X POST http://localhost:8080/api/v1/books/1/read -H "X-User-ID: 42"

# 4. Статистика -> classic: 1
curl.exe http://localhost:8080/api/v1/stats/categories

# 5. Повторное чтение -> 200, в логах cache hit, статистика -> classic: 2
curl.exe -s -i -X POST http://localhost:8080/api/v1/books/1/read -H "X-User-ID: 42"
curl.exe http://localhost:8080/api/v1/stats/categories
```

Ожидаемые строки в логе `subscription-service`: `cache miss`, `consumed book.read`, `cache hit`.

## Kafka и Redis

- Топик `book.read` (3 партиции, ключ — `category_id`). Создаётся сервисом `kafka-init` до старта consumer'а.
- Событие: `{"event_id":"...","user_id":"42","book_id":1,"category_id":"classic","read_at":"..."}`.
- Producer: `library-service` (`kafka.Writer`, `Async: true`, таймаут 2 с; ошибка отправки только логируется и не влияет на ответ `200`).
- Consumer: `subscription-service`, группа `subscription-service`; идемпотентность через таблицу `processed_events(event_id UUID PRIMARY KEY)`.

Redis-кэш в `subscription-service`:
- ключ `access:{user_id}:{category_id}` → JSON `{"allowed":true,"expires_at_unix":...,"reason":"active"}`;
- TTL = `min(5 минут, время до окончания подписки)`;
- `CreateSubscription` сразу прогревает ключ; при недоступном Redis проверка идёт через PostgreSQL.

## Тесты и покрытие

Unit-тесты не требуют запущенных PostgreSQL/Redis/Kafka: используются заглушки, `pgxmock` и `miniredis`.

```powershell
docker compose --profile tools run --rm dev go test ./...
```

Покрытие (без сгенерированного кода `internal/pb` и точки входа `cmd`):

```powershell
docker compose --profile tools run --rm dev sh -c "go test -coverprofile=cover.out ./... && grep -v -E '^libkey/(cmd|internal/pb)/' cover.out > cover.filtered.out && go tool cover -func=cover.filtered.out"
```

Фактический результат:

- `internal/library` — 98.0%
- `internal/subscription` — 94.7%
- `internal/platform` — 100.0%
- **итого (`total`) — 96.4%**

## Структура проекта

```
Libkey/
├── api/access.proto                 # gRPC-контракт SubscriptionService
├── cmd/
│   ├── library/main.go              # точка входа library-service
│   └── subscription/main.go         # точка входа subscription-service
├── deploy/
│   ├── Dockerfile.dev               # Go + protoc для команд разработки
│   ├── Dockerfile.library
│   └── Dockerfile.subscription
├── docs/swagger.json                # OpenAPI-описание REST API
├── internal/
│   ├── library/                     # модель, репозиторий, сервис, HTTP, gRPC-клиент, Kafka-продюсер
│   ├── subscription/                # модель, репозиторий, Redis-кэш, сервис, gRPC-сервер, Kafka-consumer
│   ├── pb/access/                   # сгенерированный из proto Go-код (коммитится)
│   └── platform/env.go              # чтение переменных окружения
├── docker-compose.yml
├── go.mod, go.sum
└── README.md
```

## Ссылки

- GitHub: https://github.com/p0m1dorka2004/Libkey
- Swagger: `http://localhost:8080/docs` (файл `docs/swagger.json`)
- Сертификат Stepik: `docs/stepik-certificate.pdf` (добавить перед сдачей)
- Презентация: `docs/slides.pdf` (добавить перед сдачей)
