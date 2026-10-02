# Сервис бронирования комнат

Небольшой REST-сервис на Go для пользователей, комнат и бронирований. Данные хранятся в PostgreSQL.

Запуск:

```sh
docker compose up --build
```

Проверки:

```sh
go test ./...
golangci-lint run ./...
```

После запуска интерфейс доступен на [http://localhost:8080](http://localhost:8080), а проверка состояния — на `/health`.

Перед бронированием создайте пользователей и комнаты через API:

```sh
curl -X POST http://localhost:8080/api/users -H 'Content-Type: application/json' -d '{"name":"Анна"}'
curl -X POST http://localhost:8080/api/rooms -H 'Content-Type: application/json' -d '{"name":"Переговорная", "capacity":8}'
```

Основные маршруты: `GET/POST /api/users`, `GET/POST /api/rooms`, `GET/POST /api/bookings`; для каждой сущности доступны `GET/PUT/DELETE /api/<entity>/{id}`.

Создать бронирование для конкретной комнаты:

```json
POST /api/bookings
{"room_id":1,"user_id":1,"start_time":"2026-10-02T12:00:00Z","end_time":"2026-10-02T13:00:00Z","description":"Встреча"}
```

Чтобы подобрать комнату, не передавайте `room_id`, а укажите `capacity`. Сервис выберет свободную комнату с минимальной подходящей вместимостью. При пересечении периода для комнаты по идентификатору ответит `409` и, если возможно, добавит `suggestion` с альтернативной комнатой.

Настройки передаются через переменные окружения: `DATABASE_URL` (обязательная) и `APP_PORT` (по умолчанию `8080`).
