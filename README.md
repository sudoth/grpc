# Blog Microservice

Это минимальная реализация задания 1. Сервер возвращает захардкоденные ответы, без реального хранилища.

## Как запустить локально

Скопируйте проект и выполните:

```bash
go mod download
go run ./cmd/server
```

После начала работы сервера, можно отправить запросы на него. Например:

```bash
# Через HTTP gateway
curl "http://localhost:8080/v1/posts?limit=10&offset=0" | jq

# С пользовательским заголовком
curl -H "x-user-id: user123" "http://localhost:8080/v1/posts?limit=5&offset=0" | jq

# Создать новый пост
curl -X POST "http://localhost:8080/v1/posts" \
  -H "Content-Type: application/json" \
  -H "x-user-id: alice" \
  -d '{"body": "Это мой первый пост через HTTP API!"}' | jq

# Редактировать пост
curl -X PUT "http://localhost:8080/v1/posts/1" \
  -H "Content-Type: application/json" \
  -H "x-user-id: alice" \
  -d '{"body": "Отредактированный текст поста"}' | jq

# Поставить лайк
curl -X POST "http://localhost:8080/v1/posts/1:like" \
  -H "Content-Type: application/json" \
  -H "x-user-id: bob" \
  -d '{}' | jq

# Убрать лайк
curl -X POST "http://localhost:8080/v1/posts/1:unlike" \
  -H "Content-Type: application/json" \
  -H "x-user-id: bob" \
  -d '{}' | jq

# Удалить пост
curl -X DELETE "http://localhost:8080/v1/posts/1" \
  -H "x-user-id: alice" | jq
```

Так же через браузер можно проверить его страничку

```bash
open http://localhost:8080/swagger/
```

P.S. Это мой первый большой проект, так что я буду рад любым замечаниям и советам по его структуре и работоспособности.