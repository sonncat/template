# Trip Service

Учебный сервис поездок на Go и PostgreSQL. Сервис создаёт, получает и завершает поездки, сохраняет координаты и возвращает маршрут. Если активная поездка долго не присылает координаты, сервис запрашивает их через Push Service.

## Запуск

Для запуска нужны Go, Docker и `tripgoctl`. Версия Go указана в `go.mod`. Для примеров ниже также нужны `curl` и Python 3.

Из корня проекта поднимите окружение четвёртой лабораторной работы:

```bash
tripgoctl cluster start
tripgoctl environment start
tripgoctl connect
```

Состав окружения указан в `environment.toml`: PostgreSQL, средства наблюдаемости, Push Service и Redpanda с Console. `tripgoctl environment start` создаёт локальный `.env` с адресами компонентов, а `tripgoctl connect` показывает эти адреса.

Примените миграции и запустите сервис:

```bash
make migrate
make migrate-status
make run
```

`make run` сначала загружает `.env.example`, затем `.env`, поэтому локальные значения имеют приоритет. Проверьте адреса `DATABASE_URL`, `PUSH_GRPC_ADDR`, `BROKER_BROKERS` и OTLP в `.env`: они должны соответствовать текущему окружению. Локальный `.env` не добавляется в Git.

Адрес сервиса задаётся `HTTP_ADDR`. В примерах используется `localhost:8080`:

```bash
curl -i http://localhost:8080/health
curl -i http://localhost:8080/ready
```

`/health` показывает, что процесс работает; `/ready` также проверяет доступность базы данных.

## HTTP API

Контракт находится в `contracts/openapi/trip-service.openapi.yaml`. Основные операции:

| Метод и путь | Действие |
|---|---|
| `POST /api/v1/trips` | Создать поездку |
| `GET /api/v1/trips/{tripId}` | Получить поездку |
| `POST /api/v1/trips/{tripId}/finish` | Завершить поездку |
| `POST /api/v1/trips/{tripId}/positions` | Сохранить координату |
| `GET /api/v1/trips/{tripId}/positions` | Получить маршрут |

Для проверки создайте поездку с новым идентификатором водителя:

```bash
DRIVER_ID=$(python3 -c 'import uuid; print(uuid.uuid4())')

RESPONSE=$(curl -fsS -X POST http://localhost:8080/api/v1/trips \
  -H 'Content-Type: application/json' \
  -d "{\"user_id\":\"5cb72c04-7650-45c9-a79b-bcdba0631e0c\",\"driver_id\":\"$DRIVER_ID\",\"start_point\":{\"latitude\":59.9398,\"longitude\":30.3146},\"end_point\":{\"latitude\":59.9290,\"longitude\":30.3626},\"price\":1450}")

printf '%s\n' "$RESPONSE"
TRIP_ID=$(printf '%s' "$RESPONSE" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
printf 'TRIP_ID=%s\n' "$TRIP_ID"
```

Сохраните координату и получите маршрут:

```bash
curl -i -X POST "http://localhost:8080/api/v1/trips/$TRIP_ID/positions" \
  -H 'Content-Type: application/json' \
  -d "{\"coordinates\":{\"latitude\":59.93,\"longitude\":30.33},\"recorded_at\":\"$(date -u +%FT%TZ)\"}"

curl -i "http://localhost:8080/api/v1/trips/$TRIP_ID/positions"
```

Маршрут возвращает все точки в порядке `recorded_at`, а при совпадении времени — по `id`. Для несуществующей поездки возвращается `404 trip_not_found`; сохранить координату завершённой поездки нельзя — возвращается `409 trip_completed`. Некорректные координаты, дата или дата более чем на минуту в будущем дают `400 invalid_request`.

Получить и завершить созданную поездку:

```bash
curl -i "http://localhost:8080/api/v1/trips/$TRIP_ID"
curl -i -X POST "http://localhost:8080/api/v1/trips/$TRIP_ID/finish"
```

Ошибки возвращаются в формате `application/problem+json` со стабильным полем `code`. Внутренние детали ошибок базы в ответ не попадают.

## gRPC API

Контракт находится в `contracts/proto/trip/v1/trip_service.proto`. Сервер слушает `GRPC_ADDR`, поддерживает gRPC Health и reflection. Для примеров нужен установленный `grpcurl`; команды ниже используют адрес по умолчанию `localhost:9091`.

| Метод `tripgo.trip.v1.TripService` | Действие |
|---|---|
| `CreateTrip` | Создать поездку |
| `GetTrip` | Получить поездку |
| `FinishTrip` | Завершить поездку |
| `AddPosition` | Сохранить координату |
| `ListPositions` | Получить координаты с необязательными `from`, `to` и `limit` |

Для запроса созданной выше поездки, если переменная `TRIP_ID` ещё доступна в терминале:

```bash
grpcurl -plaintext localhost:9091 list
grpcurl -plaintext -d "{\"trip_id\":\"$TRIP_ID\"}" \
  localhost:9091 tripgo.trip.v1.TripService/GetTrip
```

В `CreateTrip` цена и обе координаты каждой точки обязательны; в `AddPosition` обязательны обе координаты. Нулевые значения допустимы, но должны быть переданы явно. Поля proto используют явное присутствие: клиенты, сгенерированные по старой версии контракта, могут не отправить нулевые значения по сети и должны быть обновлены.

| Ошибка | gRPC | HTTP |
|---|---|---|
| Ошибка валидации | `InvalidArgument` | `400` |
| Поездка не найдена | `NotFound` | `404` |
| Поездка уже завершена | `FailedPrecondition` | `409` |
| У водителя есть активная поездка | `AlreadyExists` | `409` |
| Внутренняя ошибка | `Internal` | `500` |

Отмена и истечение срока запроса передаются как `Canceled` и `DeadlineExceeded`. Внутренние детали клиенту не возвращаются.

## События и команды Kafka

Топики создаёт окружение `tripgoctl`. Адрес брокера и Redpanda Console показывает `tripgoctl connect`; форматы описаны в `contracts/events/README.md`.

| Топик | Назначение | Ключ | Заголовки |
|---|---|---|---|
| `trip.events.v1` | Событие `trip.completed` после завершения поездки | `trip_id` | `event_type`, `event_id`, `content-type`, `traceparent` при наличии контекста |
| `trip.commands.v1` | Команда создания поездки, группа `trip-service` | `driver_id` | `content-type`; опционально `traceparent` |
| `trip.commands.v1.dlq` | Необработанные команды | исходный ключ | исходные заголовки и `dlq.*` |

В событии и заголовке `event_id` одинаковый UUID. Событие формируется после коммита завершения поездки. Если сервис упадёт между коммитом БД и публикацией или публикация не удастся, событие может потеряться; статус поездки при этом не откатывается. При сетевом таймауте также возможна ситуация, когда брокер принял событие, но подтверждение не дошло. Гарантированной атомарной публикации здесь нет; для неё нужен transactional outbox.

Consumer проверяет JSON и бизнес-правила. Создание поездки и запись `command_id` в `processed_commands` выполняются в одной транзакции. Повтор с тем же `command_id` не создаёт вторую поездку. Команды одной партиции обрабатываются по порядку, разные партиции — параллельно с ограничением `CONSUMER_WORKERS`.

Необработанная команда отправляется в DLQ без повторной бизнес-обработки; в заголовки добавляются `dlq.reason`, `dlq.error`, `dlq.original_topic`, `dlq.original_partition`, `dlq.original_offset` и `dlq.occurred_at`. Offset подтверждается после создания поездки, обнаружения повтора или успешной отправки в DLQ. Если отправить в DLQ или подтвердить offset не удалось, offset не продвигается: после пересоздания сессии сообщение может прийти повторно. Созданная поездка защищена от повтора через `command_id`.

Для ручной проверки откройте Console из `tripgoctl connect`, выберите `trip.commands.v1` → **Produce Record** и сформируйте новые идентификаторы:

```bash
python3 - <<'PY'
import datetime
import json
import uuid

driver_id = str(uuid.uuid4())
command = {
    "command_id": str(uuid.uuid4()),
    "user_id": str(uuid.uuid4()),
    "driver_id": driver_id,
    "start_point": {"latitude": 59.9398, "longitude": 30.3146},
    "end_point": {"latitude": 59.929, "longitude": 30.3626},
    "price": 1450,
    "issued_at": datetime.datetime.now(datetime.timezone.utc).isoformat(),
}
print("Key:", driver_id)
print("Value:", json.dumps(command))
PY
```

Вставьте `Key` как текст и `Value` как JSON, добавьте заголовок `content-type: application/json` и отправьте сообщение. Повторная отправка того же JSON с тем же ключом должна учитываться как `duplicate`. Некорректный JSON должен появиться в DLQ; следующая команда в той же партиции продолжит обрабатываться.

## Архитектура

Зависимости собираются в `internal/container`. HTTP-обработчики вызывают usecase, usecase работает с доменной моделью и интерфейсами репозитория и менеджера транзакций. Реализации репозитория и инфраструктуры работают с PostgreSQL.

- `internal/http/trip` и `internal/http/position` — HTTP-обработчики поездок и координат
- `internal/transport/http` — адаптер сгенерированного OpenAPI-интерфейса, health и ready
- `internal/usecase/trip` и `internal/usecase/position` — сценарии работы сервиса
- `internal/domain` — модель и доменные правила
- `internal/repository/trip` — запросы к данным поездок и координат
- `internal/infra/postgres` — подключение к базе, транзакции и инструментирование запросов
- `internal/worker/positions` — сканер устаревших поездок, очередь и воркеры
- `internal/gateway/push` — gRPC-клиент Push Service с одним переиспользуемым соединением
- `internal/grpc/trip` — обработчики gRPC и преобразование protobuf
- `internal/infra/kafka` — producer событий о завершении поездки
- `internal/consumer/tripcommands` — consumer команд, подтверждение offset и DLQ
- `internal/service` — обработка команд и публикация событий после завершения поездки
- `internal/infra/telemetry` — провайдеры трасс и метрик

Интерфейсы зависимостей объявлены на стороне потребителя. OpenAPI ожидает один объект со всеми методами, поэтому адаптер в `internal/transport/http` передаёт вызовы отдельным обработчикам. После переноса директорий Go-пакеты PostgreSQL, транзакций и репозитория сохранили имена `db`, `txmanager` и `repository`.

## Транзакции и конкурентные запросы

Для транзакций явно выбран PostgreSQL `Read Committed`. Он позволяет работать с зафиксированными данными, а защиту конкретных операций обеспечивают ограничения и запросы базы:

- частичный уникальный индекс не допускает две активные поездки одного водителя
- условный `UPDATE` по активному статусу не позволяет повторно завершить поездку
- сохранение координаты обновляет строку активной поездки и блокирует её до конца транзакции, поэтому параллельное завершение не проходит между проверкой статуса и вставкой координаты

Создание поездки и записи её истории выполняются в одной транзакции. Сохранение координаты и обновление `last_position_at` тоже выполняются вместе через `TxManager`. Время сравнивается в SQL с помощью `GREATEST`: старая точка сохраняется в маршруте, но не уменьшает время последней координаты. Вложенный вызов менеджера переиспользует транзакцию из контекста.

## Опрос устаревших поездок

```text
сканер → ограниченная очередь → воркеры → Push Service
```

Один сканер по тикеру делает SQL-запрос к базе. Он выбирает активные поездки, у которых с последней координаты прошло больше `POSITION_STALE_AFTER`. Если координат ещё не было, время отсчитывается от `started_at`. Сначала идут поездки, которые молчат дольше. Для этого запроса добавлен частичный индекс по `COALESCE(last_position_at, started_at)` и `id`.

Задачи попадают в буферизованный канал, который разбирает фиксированное число воркеров. Горутина на каждую поездку не создаётся. Защищённая мьютексом структура не позволяет повторно поставить поездку, пока её задача ожидает или выполняется. Если координата пришла до начала обработки, воркер пропустит отменённую задачу. Отдельно учитывается координата, пришедшая во время текущей выборки, до постановки задачи в очередь.

Сканер не ждёт свободного места. При полной очереди задача отбрасывается, записывается предупреждение и увеличивается `tripgo.stale_checks` с результатом `dropped`. Поездка остаётся в базе и может снова попасть в выборку на следующем тике.

После завершения попытки запроса к Push Service для этой поездки выдерживается пауза `POSITION_CHECK_INTERVAL`. Она действует и после ошибки или паники. Пока пауза не закончилась, повторный запрос не отправляется; другие поездки при этом не блокируются. Время окончания паузы временно хранится в памяти, устаревшие записи очищаются при проверках сканера. После перезапуска сервиса это состояние не сохраняется.

Каждая попытка вызова Push Service выполняется с таймаутом. Автоматических ретраев нет: если устройство не ответило, поездка может снова попасть в выборку после окончания паузы.

Выборка намеренно идёт без `LIMIT`, а очередь работает по FIFO: первой из неё берут задачу, которую первой поставили. Поэтому большая выборка может не поместиться в очередь, а между тиками общий порядок по давности не гарантирован.

## Конфигурация

Пример находится в `.env.example`. Адреса конкретного окружения записываются в `.env` при `tripgoctl environment start`; проверить их можно через `tripgoctl connect`.

| Переменная | Значение по умолчанию | Назначение |
|---|---:|---|
| `POSITION_CHECK_INTERVAL` | `30s` | Период проверки устаревших поездок |
| `POSITION_STALE_AFTER` | `60s` | Время без координат, после которого поездка считается устаревшей |
| `POSITION_WORKERS` | `4` | Количество воркеров |
| `POSITION_QUEUE_SIZE` | `100` | Вместимость очереди |
| `PUSH_REQUEST_TIMEOUT` | `1s` | Таймаут вызова Push Service |
| `PUSH_GRPC_ADDR` | Адрес окружения в `.env` | gRPC-адрес Push Service |
| `GRPC_ADDR` | `:9091` | Адрес gRPC-сервера |
| `GRPC_REQUEST_TIMEOUT` | `10s` | Таймаут входящего gRPC-запроса |
| `BROKER_BROKERS` | Адрес окружения в `.env` | Адреса брокеров через запятую |
| `BROKER_PUBLISH_TIMEOUT` | `3s` | Таймаут публикации в Kafka и коммита offset |
| `TRIP_EVENTS_TOPIC` | `trip.events.v1` | Топик событий |
| `TRIP_COMMANDS_TOPIC` | `trip.commands.v1` | Топик команд |
| `TRIP_COMMANDS_DLQ_TOPIC` | `trip.commands.v1.dlq` | Топик необработанных команд |
| `CONSUMER_GROUP` | `trip-service` | Группа consumer |
| `CONSUMER_WORKERS` | `4` | Максимум параллельно обрабатываемых партиций |
| `CONSUMER_BATCH_SIZE` | `100` | Максимум сообщений за одно чтение |
| `CONSUMER_RECONNECT_INTERVAL` | `1s` | Задержка перед пересозданием сессии consumer после ошибки |

Остальные параметры: `HTTP_ADDR` и `HTTP_*_TIMEOUT` задают HTTP-сервер, `DATABASE_*` — подключение и таймауты базы, `SHUTDOWN_TIMEOUT` — общий бюджет остановки, `LOG_LEVEL` — уровень логов, `OTEL_*` — параметры OpenTelemetry. `DATABASE_QUERY_TIMEOUT` также ограничивает запрос сканера к базе.

## Телеметрия

Сервис пишет структурированные JSON-логи через `log/slog`, а метрики и трейсы отправляет через OpenTelemetry. Адреса Grafana, Prometheus и Jaeger показывает `tripgoctl connect`.

Посмотреть, какие запросы дошли до Push Service:

```bash
tripgoctl environment logs push-service
```

В Prometheus и Grafana можно посмотреть, в частности:

```text
http_server_request_duration_seconds_count
http_server_active_requests
db_client_operation_duration_seconds_count
tripgo_positions_saved_total
tripgo_stale_checks_total
tripgo_position_requests_queue_size
tripgo_position_requests_workers_active
tripgo_position_requests_total
tripgo_position_requests_duration_seconds_count
rpc_server_duration_seconds_count
rpc_client_duration_seconds_count
messaging_publish_duration_seconds_count
tripgo_events_published_total
tripgo_commands_consumed_total
tripgo_consumer_lag
```

У `tripgo_stale_checks_total` есть результаты `queued`, `duplicate` и `dropped`. Счётчик `tripgo_position_requests_total` различает `success`, `error`, `cancelled` и `dropped`. `cancelled` означает, что координата пришла, пока задача ждала в очереди; такой случай не попадает в гистограмму длительности вызова Push Service. Спан обработки задачи связан со спаном проверки через span link — ссылку между асинхронными операциями. Вызов Push Service записывается отдельным дочерним спаном обработки.

Метрики gRPC содержат метод и код статуса. `tripgo_events_published_total` различает `ok` и `error`, `tripgo_commands_consumed_total` — `ok`, `duplicate` и `dlq`; `tripgo_consumer_lag` показывает суммарное отставание группы. `messaging_publish_duration_seconds_count` содержит метку топика.

Трейсы HTTP, gRPC, Kafka и PostgreSQL доступны в Jaeger. Контекст W3C TraceContext передаётся в gRPC-метаданных и заголовках Kafka. SQL-трейсер добавляет имя коллекции для известных ему таблиц; при добавлении новых таблиц его правила нужно расширять.

## Тесты и генерация

```bash
make test
make test-integration
make test-kafka-integration
make lint
make generate
```

`make test` запускает тесты с `-race` и `-count=2`, а также показывает покрытие домена и usecase. В тестах фоновых компонентов используется `goleak`; тики и внешние зависимости в unit-тестах управляются тестами. Для интеграционных тестов нужны запущенный PostgreSQL, актуальный `.env` и применённые миграции. `make test-kafka-integration` дополнительно использует Redpanda: создаёт уникальные тестовые топики и группу, проверяет запись в БД и offset, затем удаляет эти ресурсы и тестовую поездку. При ошибке очистки имена ресурсов выводятся в сообщении теста.

`make generate` обновляет OpenAPI, protobuf и моки. Для генерации нужен установленный `protoc`; Go-плагины указаны в `go.mod` и собираются командой `make generate`. Результаты находятся в `api`, `internal/generated` и рядом с соответствующими пакетами. Для `make lint` используется `bin/golangci-lint`; в проекте применялся golangci-lint 2.15.0:

```bash
mkdir -p bin
curl -sSfL https://golangci-lint.run/install.sh | sh -s -- -b ./bin v2.15.0
```

Для `make test` явно указан `GOTOOLCHAIN=go1.26.0+auto` из-за встречавшейся ошибки поиска `covdata` при автоматическом переключении версии Go.

## Остановка

По `SIGINT` или `SIGTERM` HTTP и gRPC перестают принимать запросы и ожидают текущие. Затем consumer прекращает чтение и дорабатывает полученный пакет, останавливается сканер, воркеры дорабатывают очередь в пределах общего `SHUTDOWN_TIMEOUT`. После этого закрываются клиенты, телеметрия и пул базы.

Если общий срок истёк, ожидающие операции отменяются, ошибки закрытия записываются в лог. При этом успешную отправку оставшейся телеметрии и завершение всех действий по очистке до истечения срока гарантировать нельзя.
