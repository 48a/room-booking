# Сервис бронирования комнат

Небольшой REST-сервис на Go для пользователей, комнат и бронирований. Данные хранятся в PostgreSQL.

Запуск:

```sh
docker compose up --build
```

Логи приложения собирает Vector и отправляет в VictoriaLogs. Посмотреть их можно в [веб-интерфейсе VictoriaLogs](http://localhost:9428/select/vmui/) или через API:

```sh
curl http://localhost:9428/select/logsql/query -d 'query=service:app' -d 'limit=20'
```

Каждая запись содержит время, уровень, читаемое сообщение, `environment=local`, `replica` (имя контейнера) и `service`. HTTP-запросы приложения также содержат метод, путь, статус и длительность в миллисекундах; запросы `/health` не пишутся. Создание, изменение, удаление и конфликт бронирования пишутся отдельными событиями с идентификаторами без описания встречи. Ошибки подключения к БД и миграций пишутся при запуске, внутренние ошибки запросов — с причиной. Vector читает stdout приложения через Docker socket. Новые сообщения собираются с момента запуска Vector.

## Minikube

Нужны `minikube`, `kubectl` и `helm`. VictoriaLogs и Vector устанавливаются официальными Helm charts в namespace `logging`; Vector читает `/var/log/pods` и выбирает только Pod с меткой `app=room-booking`. PostgreSQL остаётся в namespace `default`, его логи не собираются.

```sh
minikube start
helm repo add vector https://helm.vector.dev
helm repo update vector
helm upgrade --install vls oci://ghcr.io/victoriametrics/helm-charts/victoria-logs-single --version 0.13.10 -n logging --create-namespace -f k8s/victoria-logs-values.yaml --wait
helm upgrade --install vector vector/vector --version 0.59.0 -n logging -f k8s/vector-values.yaml --wait
minikube image build -t room-booking:latest .
kubectl apply -f k8s/secret.yaml -f k8s/configmap.yaml -f k8s/service.yaml -f k8s/statefulset.yaml
kubectl rollout status statefulset/postgres
kubectl apply -f k8s/deployment.yaml
kubectl rollout status deployment/room-booking
```

VictoriaLogs хранит логи 7 дней на PVC объёмом 2 GiB. Для просмотра откройте локальный доступ в отдельном терминале:

```sh
kubectl -n logging port-forward svc/vls-victoria-logs-single-server 19428:9428
```

Интерфейс: [http://localhost:19428/select/vmui/](http://localhost:19428/select/vmui/). Проверить доставку записи можно так:

```sh
kubectl exec deployment/room-booking -- wget -qO- http://127.0.0.1:8080/api/users/
curl http://localhost:19428/select/logsql/query -d 'query=service:app' -d 'limit=20'
```

В Kubernetes у записи `environment=minikube`, а `replica` содержит имя Pod. Настройки Helm находятся в `k8s/victoria-logs-values.yaml` и `k8s/vector-values.yaml`.

Проверки:

```sh
go test ./...
golangci-lint run ./...
```

Веб-интерфейс доступен на [http://localhost:8080](http://localhost:8080), проверка состояния — на `/health`. Страница встроена в бинарник, отдельные файлы не нужны.

Интерфейс покрывает все маршруты, кроме `/health`: вкладки «Пользователи», «Комнаты» и «Бронирования», в каждой создание, правка и удаление записей. Правка выполняется через `PUT`: нажмите «Изменить» в строке — форма переключится в режим сохранения и покажет, что редактируется.

Основные маршруты: `GET/POST /api/users`, `GET/POST /api/rooms`, `GET/POST /api/bookings`; для каждой сущности доступны `GET/PUT/DELETE /api/<entity>/{id}`. Те же запросы вручную:

```sh
curl -X POST http://localhost:8080/api/users -H 'Content-Type: application/json' -d '{"name":"Анна"}'
curl -X POST http://localhost:8080/api/rooms -H 'Content-Type: application/json' -d '{"name":"Переговорная", "capacity":8}'
```

Создать бронирование для конкретной комнаты:

```json
POST /api/bookings
{"room_id":1,"user_id":1,"start_time":"2026-10-02T12:00:00Z","end_time":"2026-10-02T13:00:00Z","description":"Встреча"}
```

Чтобы подобрать комнату, не передавайте `room_id`, а укажите `capacity` (в интерфейсе оставьте поле «Комната» пустым и заполните «Вместимость»). Сервис выберет свободную комнату с минимальной подходящей вместимостью. При пересечении периода для комнаты по идентификатору ответит `409` и, если возможно, добавит `suggestion` с альтернативной комнатой. `PUT /api/bookings/{id}` при пересечении ведёт себя так же.

Коды ответа: `400` — некорректный запрос (причина в `error`), `404` — нет сущности, `409` — период занят, `500` — внутренняя ошибка сервиса, причина которой пишется в лог, а не в ответ.

## Настройки

Всё задаётся переменными окружения.

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `DATABASE_URL` | — | Обязательная. Строка подключения к PostgreSQL. |
| `APP_PORT` | `8080` | Порт HTTP-сервера. |
| `DB_MAX_CONNECTIONS` | `10` | Размер пула соединений. |
| `DB_CONNECT_TIMEOUT` | `10s` | Таймаут установки соединения. |
| `DB_QUERY_TIMEOUT` | `5s` | Таймаут каждого запроса в БД. |

## Миграции

Схема БД описана только в `migrations/` — это единственный источник правды. Файлы встроены в бинарник через `go:embed`, поэтому в рантайм-образе отдельная папка не нужна.

Миграции применяются автоматически при старте сервиса (`internal/migrate`) на базе [golang-migrate](https://pkg.go.dev/github.com/golang-migrate/migrate/v4). Применённые версии хранятся в таблице `schema_migrations`, повторный запуск ничего не делает. На время прогона берётся блокировка, так что несколько реплик могут стартовать одновременно: миграции применит одна, остальные дождутся.

Чтобы добавить миграцию, положите в `migrations/` пару файлов с очередным номером:

```
000002_add_something.up.sql
000002_add_something.down.sql
```

В `up` — изменение, в `down` — откат.
