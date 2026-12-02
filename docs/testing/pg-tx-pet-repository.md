# TxManager і PgPetRepository на PostgreSQL

> Задача: SCRUM-25 · Спринт 8 (ЛР6 «Тестування та валідація»)

**Критерій приймання:** інтеграційний тест транзакції з `SELECT … FOR UPDATE`.

## Що реалізовано

| Компонент | Що робить | Де в коді |
|---|---|---|
| Порт `tx.Manager` | `WithinTx(ctx, fn)`: виконує `fn` в одній транзакції; вкладений виклик приєднується до зовнішньої; `tx.AfterCommit` запускається лише після COMMIT | `internal/platform/tx/tx.go` |
| `pg.TxManager` | Реалізація порту на pgx: `BEGIN` → `fn` → `COMMIT`, будь-яка помилка чи паніка → `ROLLBACK`. Транзакція передається через контекст, `pg.Queries(ctx, pool)` бере її автоматично | `internal/platform/pg/pg.go` |
| Порт `pets.PetRepository` | `Create`, `ByOwner`, `ByOwnerForUpdate`, `Save` | `internal/pets/ports.go` |
| `pets.PgPetRepository` | Адаптер на запитах sqlc (`internal/platform/pg/queries/pets.sql`); `ByOwnerForUpdate` виконує `SELECT * FROM pets WHERE owner_id = $1 FOR UPDATE` | `internal/pets/postgres.go` |

## Інтеграційні тести

Файл `internal/pets/postgres_test.go`. Тести працюють зі справжнім PostgreSQL 17, адресу якого бере змінна `TEST_DATABASE_URL`; без неї вони пропускаються. У CI (job «Backend · test») база піднімається як service container, тож тести виконуються на кожен PR.

| Тест | Що перевіряє |
|---|---|
| `TestPgPetRepositoryRoundTrip` | Збереження й читання всіх полів (показники, риси, час останніх дій); повторне створення дає `ErrPetExists`, невідомий власник чи улюбленець — `ErrPetNotFound` |
| `TestPgTxForUpdateBlocksSecondWriter` | Поки перша транзакція тримає рядок через `FOR UPDATE`, друга чекає; після COMMIT вона читає вже нове значення, і обидві зміни зберігаються |
| `TestPgTxForUpdatePreventsLostUpdates` | 20 паралельних транзакцій «прочитати з блокуванням → змінити → зберегти» не гублять жодного оновлення |
| `TestPgTxRollbackDiscardsChangesAndHooks` | Помилка всередині `WithinTx` відкочує зміни, а `AfterCommit` не виконується |
| `TestPgTxNestedJoinsOuterAndRunsHooksAfterCommit` | Вкладений `WithinTx` працює в зовнішній транзакції, хук бачить закомічені дані й запускається лише після зовнішнього COMMIT |

Якщо прибрати `FOR UPDATE` з `ByOwnerForUpdate`, два тести на блокування падають (друга транзакція читає старе значення, з 20 оновлень зберігається одне).

## Запуск локально

```sh
docker run -d --name tama-test-pg -e POSTGRES_USER=test -e POSTGRES_PASSWORD=test -e POSTGRES_DB=test -p 127.0.0.1:25432:5432 postgres:17-alpine
TEST_DATABASE_URL="postgres://test:test@127.0.0.1:25432/test?sslmode=disable" go test -count=1 -run TestPg -v ./internal/pets
docker rm -f tama-test-pg
```

Тести самі застосовують міграції й видаляють створених користувачів, тож базу можна використовувати повторно.
