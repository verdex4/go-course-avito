# Лабораторная работа 4 - gRPC и события

## Запуск

```bash
tripgoctl cluster start
tripgoctl environment start
make migrate
make run
```

Генерация кода (proto + моки, используется buf вместо protoc):
```bash
make generate
```

Линтер и тесты:
```bash
make lint
make test
make test-integration
```

## Переменные окружения (лаб. 4)

- GRPC_ADDR
- PUSH_GRPC_ADDR
- PUSH_REQUEST_TIMEOUT
- BROKER_BROKERS
- TRIP_EVENTS_TOPIC
- TRIP_COMMANDS_TOPIC
- TRIP_COMMANDS_DLQ_TOPIC
- CONSUMER_GROUP

## gRPC-методы

Сервер слушает `GRPC_ADDR` (по умолчанию `:9091`).

| Метод | Запрос | Ответ | Описание |
|---|---|---|---|
| `CreateTrip` | `CreateTripRequest` | `Trip` | Создать поездку |
| `GetTrip` | `GetTripRequest` | `Trip` | Получить поездку по ID |
| `FinishTrip` | `FinishTripRequest` | `Trip` | Завершить поездку |
| `AddPosition` | `AddPositionRequest` | `Position` | Сохранить координату |
| `ListPositions` | `ListPositionsRequest` | `ListPositionsResponse` | Список координат |

Проверка через `grpcurl`:
```bash
grpcurl -plaintext localhost:9091 list
grpcurl -plaintext -d '{"trip_id":"<UUID>"}' localhost:9091 tripgo.trip.v1.TripService/GetTrip
```

## Маппинг ошибок

| Доменная ошибка | gRPC-код | HTTP-код |
|---|---|---|
| `ValidationError` | `INVALID_ARGUMENT` | `400` |
| `ErrTripNotFound` | `NOT_FOUND` | `404` |
| `ErrTripCompleted` | `FAILED_PRECONDITION` | `409` |
| `ErrDriverBusy` | `ALREADY_EXISTS` | `409` |
| прочее | `INTERNAL` | `500` |

Маппинг собран в одном месте - `internal/grpc/trip/status/status.go` (`From`), по аналогии с `domainerror.Problem` в HTTP-слое.

## Kafka: топики, ключи, заголовки

### `trip.events.v1` - события о завершении поездки

| Параметр | Значение |
|---|---|
| Кто пишет | этот сервис (при `FinishTrip`) |
| Ключ | `trip_id` |
| Заголовки | `event_type: trip.completed`, `event_id: <UUID>`, `content-type: application/json` |

Формат тела: JSON `TripCompletedEvent` (см. `contracts/events/README.md`).

### `trip.commands.v1` - команды создания поездки

| Параметр | Значение |
|---|---|
| Кто читает | этот сервис |
| Ключ | `driver_id` (команды одного водителя - в одной партиции, обрабатываются по порядку) |
| Consumer-группа | `trip-service` |
| DLQ | `trip.commands.v1.dlq` |

## Схема обработки ошибок consumer'а

```
Получили сообщение
       │
       ▼
Десериализация JSON
  ├─ ошибка → DLQ + коммит оффсета
  └─ успех  → Валидация полей
                ├─ ошибка → DLQ + коммит оффсета
                └─ успех  → Транзакция: INSERT processed_commands + CREATE trip
                              ├─ command_id уже есть → дубль, коммит оффсета (метрика: duplicate)
                              ├─ ErrDriverBusy      → DLQ + коммит оффсета
                              ├─ другая ошибка      → DLQ + коммит оффсета
                              └─ успех              → коммит оффсета (метрика: ok)
```

**DLQ-заголовки** при отправке в `trip.commands.v1.dlq`:
`dlq.reason`, `dlq.error`, `dlq.original_topic`, `dlq.original_partition`, `dlq.original_offset`, `dlq.occurred_at`

## Где может потеряться событие

При завершении поездки (`FinishTrip`) событие `TripCompletedEvent` публикуется **после** коммита транзакции в БД. Если сервис упадёт в промежутке между успешным коммитом транзакции и успешной публикацией в Kafka - поездка будет завершена в БД, но событие не уйдёт потребителям.

Это известное ограничение подхода «publish-after-commit». Оно решается в лаб. 5 через **transactional outbox**: событие сначала записывается в таблицу `outbox_events` внутри той же транзакции, а отдельный процесс публикует его в Kafka с гарантией at-least-once.

## Push Service

Реализация заменена на gRPC.

Интерфейс `PushGateway` не изменился - `internal/worker/positions/contract.go` остался прежним. В `container.go` создаётся gRPC-клиент и передаётся в `GRPCGateway`. HTTP-реализация сохранена в репозитории для истории, но не используется.

## Схема слоёв

```
cmd/service/main.go
      ↓
internal/container              // composition root
      ↓
internal/http/trip/*            // HTTP-транспорт
internal/grpc/trip/*            // gRPC-транспорт (новый)
      ↓
internal/usecase/trip/*         // бизнес-логика (общая для обоих транспортов)
      ↓
internal/domain/trip            // доменные ошибки и переходы состояний
internal/model                  // структуры данных
      ↓
internal/repository/trip        // работа с БД
internal/infra/kafka/           // Kafka producer (новый)
internal/consumer/tripcommands/ // Kafka consumer (новый)
internal/gateway/push/          // gRPC-шлюз Push Service (обновлён)
internal/infra/postgres         // пул соединений, менеджер транзакций
internal/infra/telemetry        // OpenTelemetry, логгер
```
