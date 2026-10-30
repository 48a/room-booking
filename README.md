# Сервис бронирования комнат

Небольшой REST-сервис на Go для пользователей, комнат и бронирований. Данные хранятся в PostgreSQL.

## Minikube

Нужны `minikube`, `kubectl` и `helm`. VictoriaLogs и Vector устанавливаются официальными Helm charts в namespace `logging`; Vector читает `/var/log/pods` и выбирает только Pod с меткой `app=room-booking`. PostgreSQL остаётся в namespace `default`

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

## Логи

Логи приложения собирает Vector и отправляет в VictoriaLogs. Посмотреть их можно в веб-интерфейсе VictoriaLogs (http://localhost:9428/select/vmui/) или через API

VictoriaLogs хранит логи 7 дней на PVC объёмом 2 GiB

## Метрики

Приложение отдаёт метрики на `/metrics` через `github.com/VictoriaMetrics/metrics`. В Minikube их собирает VictoriaMetrics Single. В Pod PostgreSQL работает отдельный контейнер `prometheuscommunity/postgres-exporter:v0.18.1`, его endpoint - `:9187/metrics`.

Для просмотра откройте port-forward в отдельном терминале:

```sh
kubectl -n monitoring port-forward svc/victoria-metrics 18428:8428
```

Метрики приложения:

| Метрика | Значение |
|---|---|
| `room_booking_http_requests_total{method,route,status}` | Количество завершённых запросов |
| `room_booking_http_request_duration_seconds{method,route,status_class}` | Гистограмма длительности HTTP-запросов в секундах |
| `room_booking_http_requests_in_flight` | Число выполняющихся запросов |
| `room_booking_booking_operations_total{operation,mode,outcome}` | Результаты операций бронирования |
| `room_booking_booking_alternatives_total{operation,result}` | Найденные и отсутствующие альтернативы при конфликте |
| `room_booking_booking_duration_seconds` | Гистограмма продолжительности успешно созданных бронирований |
| `room_booking_rooms_occupied` | Число комнат, забронированных сейчас |
| `room_booking_rooms_total` | Общее число комнат |

## Пробер

```sh
go run ./cmd/prober --url http://localhost:8080 --interval 5s
```

Пробер создаёт тестовые пользователя, комнату и бронирование,
читает бронирование и удаляет созданные объекты, остановка — Ctrl+C. Таймаут запроса — 10 секунд.

## Настройки

Всё задаётся переменными окружения.

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `DATABASE_URL` | - | Обязательная. Строка подключения к PostgreSQL. |
| `APP_PORT` | `8080` | Порт HTTP-сервера. |
| `DB_MAX_CONNECTIONS` | `10` | Размер пула соединений. |
| `DB_CONNECT_TIMEOUT` | `10s` | Таймаут установки соединения. |
| `DB_QUERY_TIMEOUT` | `5s` | Таймаут каждого запроса в БД. |

## Миграции

Схема БД описана только в `migrations/`. Файлы встроены в бинарник через `go:embed`

Миграции применяются автоматически при старте сервиса (`internal/migrate`) на базе [golang-migrate](https://pkg.go.dev/github.com/golang-migrate/migrate/v4).

Чтобы добавить миграцию, положите в `migrations/` пару файлов с очередным номером:

```
000002_add_something.up.sql
000002_add_something.down.sql
```
