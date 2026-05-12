# API организационной структуры

Небольшой REST API для работы с деревом подразделений и сотрудниками.

## Технологии

- Go, net/http
- GORM
- PostgreSQL
- goose migrations
- Docker, docker-compose

## Запуск

```bash
docker-compose up --build
```

После старта сервис будет доступен на `http://localhost:8080`.

## Миграции

Миграции применяются автоматически при запуске через docker-compose up --build
При необходимости ручной запуск через goose up

## Проверка

```bash
curl http://localhost:8080/healthz
```

## Эндпоинты

### Создать подразделение

`POST /departments/`

Body:

```json
{
  "name": "Backend",
  "parent_id": 1
}
```

### Создать сотрудника

`POST /departments/{id}/employees/`

Body:

```json
{
  "full_name": "Иван Иванов",
  "position": "Go developer",
  "hired_at": "2026-05-12"
}
```

### Получить подразделение

`GET /departments/{id}?depth=1&include_employees=true`

depth по умолчанию 1
максимум 5
include_employees по умолчанию true

### Изменить подразделение

`PATCH /departments/{id}`

Body:

```json
{
  "name": "New name",
  "parent_id": 2
}
```

### Удалить подразделение

`DELETE /departments/{id}?mode=cascade`

или

`DELETE /departments/{id}?mode=reassign&reassign_to_department_id=3`

## Поведение

- Названия подразделений уникальны в пределах одного parent_id.
- Нельзя сделать подразделение родителем самого себя.
- Нельзя переместить подразделение внутрь своего поддерева.
- cascade удаляет подразделение, сотрудников и все дочерние подразделения через FK в БД.

## Тесты

```bash
go test ./...
```
