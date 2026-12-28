# Сервис бронирования комнат

Небольшой REST-сервис на Go для пользователей, комнат и бронирований.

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
helm upgrade --install vm oci://ghcr.io/victoriametrics/helm-charts/victoria-metrics-single --version 0.50.0 -n monitoring --create-namespace -f k8s/victoria-metrics-values.yaml --wait
# Перед установкой vmalert создайте Secret для Telegram — см. раздел «Алерты».
helm upgrade --install vmalert oci://ghcr.io/victoriametrics/helm-charts/victoria-metrics-alert --version 0.52.1 -n monitoring -f k8s/vmalert-values.yaml --wait
```

## Логи

Логи приложения собирает Vector и отправляет в VictoriaLogs. Посмотреть их можно в веб-интерфейсе VictoriaLogs (http://localhost:9428/select/vmui/) или через API

VictoriaLogs хранит логи 7 дней на PVC объёмом 2 GiB

## Метрики

Приложение отдаёт метрики на `/metrics` через `github.com/VictoriaMetrics/metrics`. Их собирает VictoriaMetrics Single. В Pod PostgreSQL работает отдельный контейнер `prometheuscommunity/postgres-exporter:v0.18.1`, его endpoint - `:9187/metrics`.

Для просмотра откройте port-forward в отдельном терминале:

```sh
kubectl -n monitoring port-forward svc/victoria-metrics 18428:8428
```

Метрики приложения:

| Метрика | Значение |
|---|---|
| `room_booking_build_info{version}` | Версия приложения в метке `version`. Значение метрики всегда равно `1` |
| `room_booking_http_requests_total{method,route,status}` | Количество завершённых запросов |
| `room_booking_http_request_duration_seconds{method,route,status_class}` | Гистограмма длительности HTTP-запросов в секундах |
| `room_booking_http_requests_in_flight` | Число выполняющихся запросов |
| `room_booking_booking_operations_total{operation,mode,outcome}` | Результаты операций бронирования |
| `room_booking_booking_alternatives_total{operation,result}` | Найденные и отсутствующие альтернативы при конфликте |
| `room_booking_booking_duration_seconds` | Гистограмма продолжительности успешно созданных бронирований |
| `room_booking_rooms_occupied` | Число комнат, забронированных сейчас |
| `room_booking_rooms_total` | Общее число комнат |

## Алерты

Правила и настройка Alertmanager находятся в [k8s/vmalert-values.yaml](k8s/vmalert-values.yaml). Используется официальный [Helm chart victoria-metrics-alert](https://docs.victoriametrics.com/helm/victoria-metrics-alert/), включающий оба компонента.

| Алерт | Условие | Как долго условие должно выполняться |
|---|---|---|
| `RoomBookingAPIHighLatency` | p95 длительности ответов 2xx за 5 минут > 0,005 с | 5 минут |
| `RoomBookingAPILowAvailability` | Доля ответов без 5xx за 5 минут < 95,5% | 5 минут |
| `RoomBookingGoHighGoroutines` | `go_goroutines` > 1000 | 10 минут |
| `RoomBookingGoHighHeap` | `go_memstats_heap_alloc_bytes` > 256 MiB | 10 минут |

Alertmanager отправляет сообщения в Telegram при срабатывании и восстановлении алертов. Токен бота и ID чата читаются из Secret `alertmanager-telegram` в namespace `monitoring`.

Перед первой установкой vmalert создайте бота через `@BotFather`, отправьте ему `/start` и узнайте ID чата из `message.chat.id`. ID самого бота для этого не подходит. Cоздайте Secret (подставьте свой путь и ID чата):

```sh
kubectl -n monitoring create secret generic alertmanager-telegram \
  --from-file=bot-token=/path/to/telegram-bot-token \
  --from-literal=chat-id=123456789 \
  --dry-run=client -o yaml | kubectl apply -f -
```

## Настройки

Всё задаётся переменными окружения.

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `DATABASE_URL` | - | Обязательная. Строка подключения к PostgreSQL. |
| `APP_PORT` | `8080` | Порт HTTP-сервера. |
| `APP_VERSION` | `dev` | Версия приложения в заголовке `X-App-Version` и метрике `room_booking_build_info`. |
| `DB_MAX_CONNECTIONS` | `10` | Размер пула соединений. |
| `DB_CONNECT_TIMEOUT` | `10s` | Таймаут установки соединения. |
| `DB_QUERY_TIMEOUT` | `5s` | Таймаут каждого запроса в БД. |