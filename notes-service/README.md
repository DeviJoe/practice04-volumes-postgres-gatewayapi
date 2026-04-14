# Notes Service

Простой CRUD REST сервис на Go для хранения пользовательских заметок.

## Возможности

- регистрация и логин по `username/password`
- примитивная авторизация по Bearer-токену
- server-side HTML страницы для регистрации, логина и работы с заметками
- создание, просмотр, изменение и удаление только своих заметок
- PostgreSQL в качестве хранилища
- запуск через Docker Compose

## API

### Регистрация

```bash
curl -X POST http://localhost:8080/auth/register \
  -H "Content-Type: application/json" \
  -d '{"username":"alice","password":"secret123"}'
```

### Логин

```bash
curl -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"alice","password":"secret123"}'
```

В ответе вернется токен. Его нужно передавать в заголовке `Authorization: Bearer <token>`.

### Создание заметки

```bash
curl -X POST http://localhost:8080/notes \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <token>" \
  -d '{"title":"Первая заметка","content":"Текст заметки"}'
```

### Список заметок

```bash
curl http://localhost:8080/notes \
  -H "Authorization: Bearer <token>"
```

### Получение заметки

```bash
curl http://localhost:8080/notes/1 \
  -H "Authorization: Bearer <token>"
```

### Обновление заметки

```bash
curl -X PUT http://localhost:8080/notes/1 \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <token>" \
  -d '{"title":"Новое название","content":"Обновленный текст"}'
```

### Удаление заметки

```bash
curl -X DELETE http://localhost:8080/notes/1 \
  -H "Authorization: Bearer <token>"
```

## Запуск

```bash
docker compose up --build
```

Сервис будет доступен на `http://localhost:8080`.

## Web UI

- `GET /` перенаправляет на браузерный интерфейс
- `GET /web/register` страница регистрации
- `GET /web/login` страница входа
- `GET /web/notes` просмотр, добавление и удаление заметок
- `GET /web/notes/{id}/edit` редактирование выбранной заметки

После входа или регистрации сервис сохраняет cookie-сессию и открывает страницу заметок. Из списка заметок можно перейти в режим редактирования и обновить запись через HTML-форму.
