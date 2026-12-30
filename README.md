# Wallet Service

REST-сервис для управления балансом кошелька.

## Стек

- Go 1.27
- PostgreSQL 16
- pgx/v5, chi, slog
- Docker / docker-compose

## Что нужно для работы

- Docker Engine 24+ и Docker Compose v2
- Свободные порты `8080` и `5432`

## Запуск

### Запуск сервиса

```bash
make up
```

### Запуск тестов

```bash
make test
```

### Запуск интеграционных тестов

```bash
docker compose --env-file config.env up -d postgres
```

```bash
make test-integration
```

**Интеграционный тесты работают только с поднятой базой**

Сервис будет доступен на http://localhost:8080

## API

### Пополнение

```azure
POST /api/v1/wallet
Content-Type: application/json

{
  "walletId": "11111111-1111-1111-1111-111111111111",
  "operationType": "DEPOSIT",
  "amount": 1000
}
```

**DEPOSIT** создаёт кошелёк, если его ещё нет

### Списание

```azure
POST /api/v1/wallet
Content-Type: application/json

{
"walletId": "11111111-1111-1111-1111-111111111111",
"operationType": "WITHDRAW",
"amount": 1000
}
```

**WITHDRAW** списывает средства только при достаточном балансе

### Получение баланса

```azure
GET /api/v1/wallets/{WALLET_UUID}
```

### Ответ

```azure
{
  "walletId": "11111111-1111-1111-1111-111111111111",
  "balance": 1000
}
```

## Коды ответов

**200** — операция выполнена, баланс получен

**400** — некорректный JSON, UUID, сумма или тип операции

**404** — кошелёк не найден

**422** — недостаточно средств для WITHDRAW

**500** — непредвиденная ошибка

