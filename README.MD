# Мессенджер на Go

Веб-мессенджер поддерживает личные и групповые чаты, доставку сообщений через WebSocket, историю переписки, управление участниками, вложения и фоновые push-уведомления.

Проект рассчитан на запуск локально и в Docker Compose. Backend построен как модульный монолит. Отдельные экземпляры API могут работать за Nginx и обмениваться событиями новых сообщений через RabbitMQ. Отправка сообщений идемпотентна.

Итоговый результат захостил на https://2.26.115.13/assets/

![Веб-интерфейс мессенджера](image.png)

## Технологии

| Компонент | Стек |
| --- | --- |
| Backend | Go 1.27.3, `net/http`, `coder/websocket` |
| База данных | PostgreSQL 17, pgx/v5, Goose |
| Авторизация | Argon2id, access JWT, refresh-cookie |
| Доставка событий | RabbitMQ, Transactional Outbox, WebSocket Hub |
| Вложения | Локальный диск или S3-совместимое хранилище Garage |
| Уведомления | Web Push, VAPID, Service Worker, PWA |
| Инфраструктура | Docker, Docker Compose, Nginx |
| Frontend | HTML, CSS, JS   |
| Тестирование | Go testing, race detector, PostgreSQL integration tests |

## Реализованный функционал

### Основное ТЗ

- Регистрация, вход, выход, access JWT и обновление сессии через refresh-cookie.
- Личные чаты 1–1 и групповые чаты. Название группы, участники и роли администратора.
- Отправка и получение сообщений в реальном времени через WebSocket, подтверждение сохранения сообщения сервером.
- История переписки с пагинацией вверх, поиск по тексту сообщений внутри чата.
- Добавление и удаление участников группы администратором.

### Расширенный функционал

- Публичные username, поиск пользователей, профиль.
- Список чатов с последним сообщением, сортировкой по активности и счетчиком непрочитанных.
- Пустой личный диалог виден инициатору или участнику, который открыл его самостоятельно. После первого сообщения диалог появляется у обоих.
- Переименование группы, выдача роли администратора, проверка прав.
- Статусы прочтения, редактирование сообщений с версией, удаление, реакции, ответы с переходом к оригиналу и упоминания @username.
- Mute отдельно для каждого участника чата.
- До четырех вложений в одном сообщении, каждое до 10 мб. Выбор из файловой системы, drag&drop, просмотр изображений и скачивание.
- Rate limit на отправку сообщений, включая HTTP и WebSocket.
- Восстановление сессии после перезагрузки, переподключение WebSocket и повтор неподтвержденных сообщений.
- Push-уведомления с текстом нового сообщения на поддерживаемых устройствах, включая установленное на экран «Домой» веб-приложение на iOS.
- Единый формат ошибок, структурированные логи запросов, graceful shutdown.
- Релизное окружение с балансировкой API, брокером сообщений и общим S3-хранилищем.

## Архитектура

```mermaid
flowchart TD
    Client["Веб-клиент"] <-->|HTTP / WebSocket| Proxy["Nginx"]
    Proxy <--> API["Go API (1+ экземпляров)"]
    API <--> DB["PostgreSQL: сообщения, чаты, сессии, Outbox"]
    API <--> Storage["Garage / S3"]
    DB --> Relay["Outbox Relay"]
    Relay --> Exchange["RabbitMQ fanout exchange"]
    Exchange --> Queues["Очереди экземпляров API"]
    Queues --> Hub["WebSocket Hub"]
    Hub --> Client
    Exchange --> PushQueue["Общая очередь messenger.push"]
    PushQueue --> Worker["Push Worker"]
    Worker --> Providers["Google FCM / Apple Push / Mozilla"]
    Providers --> Device["Устройство пользователя"]
```

### Доставка сообщений

1. API проверяет права пользователя, параметры сообщения и лимит отправки.
2. В одной транзакции PostgreSQL сохраняются сообщение, его порядковый номер `seq` в чате и запись в Outbox.
3. После commit сервер подтверждает сохранение. Уникальный `client_message_id` защищает от дублирования при повторной отправке.
4. Outbox Relay публикует событие `message.created` в RabbitMQ и отмечает его опубликованным после publisher confirm.
5. Каждый экземпляр API получает событие через собственную очередь, загружает сообщение и доставляет его через локальный Hub.
6. Чтобы не спамить уведомлениями Push Worker получает событие из общей очереди, ждет до 3 секунд от публикации и проверяет актуальное прочтение, mute, членство в чате и активность сессии. Если сообщение уже прочитано на другом устройстве, push пропускается.

При временной недоступности брокера неопубликованные события остаются в БД. RabbitMQ может повторно доставить событие, поэтому клиент объединяет сообщения по ID и версии. После переподключения клиент догружает историю по курсору.

Если `AMQP_URL` отсутствует, приложение работает в локальном режиме через Hub одного процесса. Для доставки между экземплярами API и Web Push нужен RabbitMQ.

### Авторизация и безопасность

- Пароли хешируются Argon2id со случайной солью.
- Access JWT действует 15 минут и хранится в памяти вкладки.
- Refresh-токен передается в HttpOnly SameSite=Strict cookie. В базе хранится его SHA-256-хеш, а срок сессии составляет 30 дней с входа.
- При refresh хеш атомарно заменяется. Logout отзывает сессию и удаляет связанные push-подписки.
- Доступ к чату, сообщениям и вложениям проверяется на сервере. Управление группой ограничено правами администратора.
- JSON-запросы и входящие WS-кадры ограничены 16 кб. Текст сообщения ограничен 4000 Unicode-символами и транспортным лимитом.
- Лимитер использует token bucket на пользователя с емкостью 8 сообщений и пополнением 4 сообщений в секунду на экземпляр API.

### Структура проекта

```text
cmd/api/                 Точка входа, сборка зависимостей, запуск и shutdown
internal/
  auth/                  Пользователи, пароль, JWT и refresh-сессии
  users/                 Профили и поиск по username
  chats/                 Личные чаты, группы, роли и настройки
  messages/              Отправка, история, реакции, прочтения и лимитер
  attachments/           Загрузка и выдача файлов, диск и S3
  notifications/         Push-подписки и отправка Web Push
  realtime/              Hub, Transactional Outbox и RabbitMQ
  httpapi/               HTTP-обработчики, middleware и WebSocket
  postgres/              Пул соединений PostgreSQL
  config/                Конфигурация приложения
  apperr/                Ошибки и логирование
migrations/              SQL-миграции Goose
web/                     Веб-клиент, Service Worker, manifest
deploy/                  Конфигурация Nginx и Garage
compose.yaml             PostgreSQL и RabbitMQ для разработки
compose.release.yaml     Полное релизное окружение
Dockerfile               Образы API и миграций
```

## Локальный запуск

### Требования

- Go версии, указанной в `go.mod`.
- Docker Engine или Docker Desktop с Docker Compose v2.
- Node.js 22+ для клиентских тестов.
- OpenSSL для генерации локальных секретов.

Сначала goose для миграций.

```bash
go install github.com/pressly/goose/v3/cmd/goose@v3.30.0
```

Создать `.env` на свежей копии проекта.

```bash
if [ ! -f .env ]; then
  umask 077
  cat > .env <<EOF
GOOSE_DRIVER=postgres
GOOSE_DBSTRING=postgres://admin:messenger@127.0.0.1:5433/messenger?sslmode=disable
GOOSE_MIGRATION_DIR=./migrations
DATABASE_URL=postgres://admin:messenger@127.0.0.1:5433/messenger?sslmode=disable
HTTP_ADDR=:8071
JWT_SECRET=$(openssl rand -hex 32)
ATTACHMENTS_BACKEND=disk
ATTACHMENTS_DIR=tmp/attachments
AMQP_URL=amqp://messenger:messenger@127.0.0.1:5673/
SESSION_COOKIE_SECURE=false
EOF
fi
```

Запустить зависимости, применить миграции и запустить API.

```bash
docker compose up -d --wait postrges rabbitmq
"$(go env GOPATH)/bin/goose" up
go run ./cmd/api
```

Веб-интерфейс будет по адресу [http://localhost:8071/](http://localhost:8071/).

Проверить доступность API и базы данных.

```bash
curl -fsS http://localhost:8071/healthz
curl -fsS http://localhost:8071/readyz
```


Логи и запуск

```bash
mkdir -p tmp
go run ./cmd/api >> tmp/api.log 2>&1
```


### Настройка Web Push

Для уведомлений в `.env` необходимо задать `PUSH_PUBLIC_KEY`, `PUSH_PRIVATE_KEY` и `PUSH_SUBSCRIBER`. Для новой установки можно сгенерировать пару VAPID-ключей с помощью используемой в проекте библиотеки.

```bash
key_dir=$(mktemp -d)
cat > "$key_dir/main.go" <<'EOF'
package main

import (
    "fmt"
    "log"

    webpush "github.com/SherClockHolmes/webpush-go"
)

func main() {
    privateKey, publicKey, err := webpush.GenerateVAPIDKeys()
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("PUSH_PUBLIC_KEY=%s\nPUSH_PRIVATE_KEY=%s\n", publicKey, privateKey)
}
EOF
go run "$key_dir/main.go"
rm -r "$key_dir"
```

Нужно сохранить полученные значения в `.env` и задать`PUSH_SUBSCRIBER` как контактный email или HTTPS-адрес. И перезапуск API.

## Релизное окружение

Релизный Compose поднимает API, PostgreSQL, RabbitMQ, Garage, Nginx и одноразовый контейнер Goose.

Для первого запуска нужно создать `.env.release` с собственными секретами. Шаблон параметров находится в `.env.release.example`.

```bash
if [ ! -f .env.release ]; then
  umask 077
  cat > .env.release <<EOF
RELEASE_DB_PASSWORD=$(openssl rand -hex 32)
RELEASE_JWT_SECRET=$(openssl rand -hex 32)
RELEASE_RABBITMQ_PASSWORD=$(openssl rand -hex 32)
RELEASE_HTTP_PORT=8080
RELEASE_COOKIE_SECURE=false
RELEASE_S3_BUCKET=messenger-attachments
GARAGE_RPC_SECRET=$(openssl rand -hex 32)
GARAGE_ACCESS_KEY=GK$(openssl rand -hex 16)
GARAGE_SECRET_KEY=$(openssl rand -hex 32)
RELEASE_PUSH_PUBLIC_KEY=
RELEASE_PUSH_PRIVATE_KEY=
RELEASE_PUSH_SUBSCRIBER=
EOF
fi
```

Для Web Push заполнить три переменные `RELEASE_PUSH_*` текущей парой ключей и контактным адресом. При публикации за HTTPS-прокси установить `RELEASE_COOKIE_SECURE=true`.

Далее собираем докер окружение.

```bash
docker compose --env-file .env.release -f compose.release.yaml up --build -d --wait --wait-timeout 60
docker compose --env-file .env.release -f compose.release.yaml ps -a
curl -fsS http://127.0.0.1:8080/readyz
```

По умолчанию Nginx доступен на `http://127.0.0.1:8080/`.  В релизе база данных, брокер и S3-хранилище доступны внутри Docker-сети, а данные сохраняются в именованных томах.

Для запуска 2+ экземпляров API:

```bash
docker compose --env-file .env.release -f compose.release.yaml up -d --scale api=2 --wait
```

Nginx балансировщик распределяет запросы между репликами, они используют общие PostgreSQL, Garage и RabbitMQ. Каждая реплика получает события новых сообщений для своих WS-соединений. Push-уведомления обрабатываются конкурирующими потребителями одной общей очереди.

## HTTP API

Защищенные HTTP-маршруты требуют заголовок `Authorization: Bearer <access_token>`. Для JSON-запросов используется `Content-Type: application/json`. В запросах refresh и logout достаточно передать пустой JSON-объект `{}`, сессия определяется через cookie.

| Метод и путь | Поведение |
| --- | --- |
| `GET /healthz`, `GET /readyz` | Состояние процесса и доступность БД |
| `POST /auth/register` | Регистрация пользователя |
| `POST /auth/login` | Вход, access JWT и refresh-cookie |
| `POST /auth/refresh` | Ротация refresh-токена и выдача access JWT |
| `POST /auth/logout` | Отзыв сессии |
| `GET /me` | Профиль текущего пользователя |
| `PUT /me/username` | Назначение публичного username |
| `GET /users?q=` | Поиск по префиксу username, минимум два символа |
| `GET /chats` | Список чатов, превью, роли, непрочитанные и mute |
| `POST /chats/direct` | Получить или создать личный чат |
| `POST /chats/groups` | Создать группу и первого администратора |
| `PATCH /chats/{chatID}` | Переименовать группу |
| `GET /chats/{chatID}/members` | Список участников, ролей и позиций прочтения |
| `POST /chats/{chatID}/members` | Добавить участника |
| `DELETE /chats/{chatID}/members/{userID}` | Удалить участника |
| `PUT /chats/{chatID}/members/{userID}/admin` | Выдать роль администратора |
| `PUT /chats/{chatID}/mute` | Изменить уведомления для текущего участника |
| `POST /chats/{chatID}/messages` | Отправить сообщение с client_message_id |
| `GET /chats/{chatID}/messages` | История и поиск по q, пагинация через before и limit |
| `PUT /chats/{chatID}/read` | Сохранить позицию прочтения |
| `PATCH /chats/{chatID}/messages/{messageID}` | Изменить свое сообщение |
| `DELETE /chats/{chatID}/messages/{messageID}` | Удалить свое сообщение |
| `PUT /chats/{chatID}/messages/{messageID}/reactions/{reaction}` | Установить реакцию |
| `DELETE /chats/{chatID}/messages/{messageID}/reactions/{reaction}` | Удалить реакцию |
| `POST /chats/{chatID}/attachments` | Загрузить один multipart-файл до 10 МиБ |
| `GET /chats/{chatID}/attachments/{attachmentID}` | Скачать вложение отправленного сообщения |
| `GET /auth/push/key` | Получить публичный VAPID-ключ |
| `PUT /auth/push/subscription` | Сохранить подписку браузера |
| `DELETE /auth/push/subscription` | Удалить подписку браузера |
| `GET /chats/{chatID}/ws` | WebSocket Upgrade, далее авторизация первым кадром |
| `GET /`, `GET /assets/` | Веб-интерфейс |


### Пример WebSocket-протокола

После подключения к `/chats/{chatID}/ws` первым JSON-кадром передается access JWT.

```json
{"type":"auth","token":"<access_token>"}
```

После получения `ready` можно отправлять сообщения. UUID client_message_id создаётся клиентом и сохраняется при повторной отправке.

```json
{
  "type": "message.send",
  "request_id": "send-1",
  "client_message_id": "3d1dbeba-9428-494a-8a83-3426de470e9d",
  "body": "Привет!"
}
```

Типы событий сервера

| Событие | Назначение |
| --- | --- |
| `ready` | Соединение авторизовано |
| `message.accepted` | Сообщение сохранено или найден предыдущий результат |
| `message.created` | Создано сообщение |
| `message.updated` | Изменение, удаление или обновление реакции |
| `read.updated` | Изменилась позиция прочтения |
| `error` | Ошибка команды с request_id, кодом и описанием |

### Ошибки

Прикладные ошибки HTTP возвращаются в JSON с публичным сообщением, кодом и при необходимости именем поля.

```json
{
  "error": "username must contain 3-32 letters, digits or underscores",
  "code": "validation_error",
  "field": "username"
}
```

Для превышения лимита отправки API возвращает HTTP 429 и Retry-After. WebSocket передаёт аналогичную ошибку кадром `error`.

## Тестирование

```bash
go test ./...
go vet ./...
node --test web/*.test.mjs
```
