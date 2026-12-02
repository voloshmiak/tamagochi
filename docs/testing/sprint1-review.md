# Приймання інкременту Спринту 1 і демонстрація (Sprint Review)

> Задача: SCRUM-51 · Спринт 8 (ЛР6 «Тестування та валідація») · перевірено 2 грудня 2026

**Мета:** перевірити, що реалізація відповідає специфікації та критеріям приймання історій Спринту 1, і підготувати демонстрацію «реєстрація → створення улюбленця → годування».

Інкремент Спринту 1 складається з 15 задач самого спринту та 11 задач, які перейшли в Спринт 2 з метою «завершити рецензію інтеграції Спринту 1».

## Демонстрація

Сценарій для показу замовнику записується автоматично:

```sh
cd web
npm run demo
```

Playwright запускає API (`APP_ENV=dev`, сховища в пам'яті) і продакшн-збірку фронтенду. Потім він проходить сценарій у Chrome 1280×800 зі сповільненням і зберігає відео в `web/demo-video/…/video.webm`.

Кроки демонстрації (так само їх можна пройти вручну на `docker compose up` → https://localhost:8443):

1. «Ще немає облікового запису? Зареєструватися» → email, пароль (≥ 8 символів), нікнейм → «Зареєструватися». Гравець одразу потрапляє на екран «Знайомство з улюбленцем».
2. Ім'я «Мурчик» → «Створити улюбленця». На екрані з'являються картка (вигляд і стадія «Кіт · яйце»), характер, чотири показники по 80 %, наплічник зі стартовими предметами та чотири дії.
3. «Погодувати». Ситість зростає до 100 %, одне яблуко зникає з наплічника, кнопка показує «(ще 300 с)», улюбленець відповідає реплікою й анімацією.
4. «Погратися» змінює настрій і енергію.
5. Оновлення сторінки: стан і кулдауни зберігаються, бо їх рахує сервер.

## Відповідність критеріям приймання

Автотести приймання лежать у файлі `web/e2e/sprint1-acceptance.spec.ts`; запуск: `cd web && npx playwright test sprint1-acceptance`. Вони проходять у восьми профілях браузерів (див. [browser-compat.md](browser-compat.md)): 55 тестів пройшли, 1 пропущено.

| Задача | Вимога і критерій приймання | Чим перевірено | Результат |
|---|---|---|---|
| SCRUM-22 | ARCH: структура модульного моноліту (`cmd/api`, `cmd/pet-engine`, `internal/{auth,pets,social,trade,leaderboard,notify,brain}`) | Структура репозиторію; `go run ./tools/modcheck` у CI перевіряє, що модулі не імпортують один одного напряму | ✅ |
| SCRUM-23 | ARCH: схема БД users, pets, inventory, items | Міграції `internal/platform/pg/migrations/00001_users.sql`, `00002_pets.sql` | ✅ |
| SCRUM-24 | ARCH: HTTP-шар chi, JWT middleware, валідація за OpenAPI | Запит з неправильним тілом дає 400 (тест FR-PET-01: ім'я з 1 і 21 символу) | ✅ |
| SCRUM-25 | ARCH: TxManager і PetRepository на pgx/sqlc; інтеграційний тест з `FOR UPDATE` | `internal/pets/postgres_test.go` на PostgreSQL 17 ([pg-tx-pet-repository.md](pg-tx-pet-repository.md)) | ✅ (гілка `feature/SCRUM-25-pg-pet-repository`) |
| SCRUM-26 | ARCH: фронтенд React + Vite + TS, Tailwind, TanStack Query, Zustand, i18n | `npm run build`; перемикач UK/EN у шапці | ✅ |
| SCRUM-27 | FR-AUTH-01: реєстрація за email і паролем | e2e «register, log out, log in…»; `go test ./internal/auth -run Register` | ✅ |
| SCRUM-28 | FR-AUTH-03: вхід, вихід, автоматичне оновлення сесії | e2e: вихід → форма входу → вхід; `TestHandler_RefreshRotatesCookies`, `TestRefreshStore_*` | ✅ |
| SCRUM-29 | FR-PET-01: один улюбленець на гравця; некоректне ім'я відхиляє сервер | e2e: 400 на імена з 1 і 21 символу, 409 на другого улюбленця; `TestNewPet_Validation` | ✅ |
| SCRUM-30 | FR-PET-02: ситість, настрій, енергія, чистота, стадія | e2e: чотири індикатори 0–100 і стадія на картці | ✅ після виправлення (див. нижче) |
| SCRUM-31 | FR-PET-03: годувати, грати, спати, мити; клієнт надсилає лише тип дії, сервер у транзакції `FOR UPDATE` | e2e: кожна дія змінює показники; тіло запиту `{action}` за OpenAPI; `pets.Service.Perform` → `ByOwnerForUpdate` | ✅ |
| SCRUM-32 | FR-PET-04: ліниве обчислення за `updated_at`, `Pet.Recompute(now)` покритий юніт-тестами | `TestRecompute_LazyDecay`, `TestRecompute_IsIncremental`, `TestRecompute_IgnoresPastAndPresent` | ✅ |
| SCRUM-33 | FE: форми реєстрації та входу, валідація на клієнті, помилки сервера, перехід на екран улюбленця | e2e: неправильний пароль показує «Невірний email або пароль.»; після входу відкривається екран улюбленця | ✅ |
| SCRUM-34 | FR-PET-05: годування не частіше 1 разу на 5 хв; інакше 429 з часом очікування | e2e: повторне годування дає 429 і `Retry-After` 241–300 с; кнопки показують «(ще N с)» | ✅ |
| SCRUM-35 | FR-PET-06: інвентар і щоденна нагорода | e2e: після годування їжі в інвентарі на 1 менше; наплічник і кнопка нагороди на екрані | ✅ |
| SCRUM-36 | FR-PET-07: 4 стани й анімація дії; вимикається за `prefers-reduced-motion` | e2e: `data-motion` на `<html>` стає `reduce`/`full` разом із системним налаштуванням | ✅ |
| SCRUM-37 | FR-PET-09: показники не нижче 0, стан відновлюється доглядом | `TestRecompute_LazyDecay` (100 год → усі 0), `TestApply_ClampsAtZero`, `TestApply_EffectAndClamp` | ✅ |
| SCRUM-38 | FE: mobile-first екран; дії ≤ 2 натискання; показники, кулдауни, інвентар | e2e: усі дії на головному екрані (1 натискання); 360 px без горизонтальної прокрутки | ✅ |
| SCRUM-39 | NFR-SEC-01: HTTPS TLS 1.2+ з HSTS | Перевірка на `docker compose up` (див. нижче) | ✅ |
| SCRUM-40 | NFR-SEC-02: паролі лише як хеш | `BcryptHasher`; у БД `password_hash` починається з `$2a$` (див. нижче) | ✅ |
| SCRUM-41 | NFR-SEC-03: JWT у cookie HttpOnly, Secure, SameSite; access ≤ 15 хв, refresh ≤ 30 днів з ротацією | e2e: `Set-Cookie` має `HttpOnly` і `SameSite=Strict`, термін access ≤ 15 хв, refresh ≤ 30 днів і лише для `/api/v1/auth`; `document.cookie` токенів не бачить. `Secure` ставиться за HTTPS | ✅ |
| SCRUM-42 | NFR-SEC-06: секрети в env; є `.env.example` | `.env.example` у репозиторії, `.env` у `.gitignore` | ✅ |
| SCRUM-43 | NFR-USA-01: 360 px – десктоп | e2e «the home screen fits a 360 px wide screen» у 8 профілях | ✅ |
| SCRUM-44 | NFR-MNT-01: OpenAPI як джерело контракту, генерований TS-клієнт | `api/openapi.yaml` → `internal/api/oapi`, `web/src/api/schema.d.ts` (`make generate-api`) | ✅ |
| SCRUM-45 | NFR-MNT-02: міграції goose застосовуються автоматично | Лог `api` на `docker compose up` (див. нижче) | ✅ |
| SCRUM-46 | NFR-MNT-04: CI на кожен PR; злиття при невдалому CI заборонено | `.github/workflows/ci.yml` запускається на кожен PR. Ruleset `main` вимагає PR і лінійну історію, але **не вимагає зелених перевірок** | ⚠️ див. зауваження 2 |
| SCRUM-47 | NFR-MNT-06: середовище однією командою | `docker compose up --build` на чистому клоні (див. нижче) | ✅ |
| SCRUM-48 | PO: специфікація затверджена, AC сформульовані | AC записані в описах задач Jira; ця таблиця перевіряє саме їх | ✅ |

### Перевірка на повному стеку (`docker compose up --build`)

Перевірено 2 грудня 2026 на Docker Desktop (Windows 11). Усі 10 сервісів піднялися й стали `healthy`: `postgres`, `redis`, `api` ×2, `pet-engine`, `caddy`, `mailpit`, `prometheus`, `alertmanager`, `grafana`.

| Що | Команда | Результат |
|---|---|---|
| HTTP → HTTPS | `curl -s -o /dev/null -w "%{http_code} %{redirect_url}" http://localhost:8080/` | `308 https://localhost:8443/` |
| HSTS | `curl -skI https://localhost:8443/` | `Strict-Transport-Security: max-age=31536000; includeSubDomains` |
| TLS 1.1 заборонено | `curl -sk --tls-max 1.1 https://localhost:8443/` | з'єднання не встановлюється (curl exit 35) |
| TLS 1.2 працює | `curl -sk --tlsv1.2 --tls-max 1.2 https://localhost:8443/` | `200` |
| Міграції | `docker compose logs api` | `migration applied` для кожної нової версії, далі `database schema is up to date version=9` |
| Cookie за HTTPS | `POST /api/v1/auth/login` | `access_token`: `Path=/`, термін 15 хв, `HttpOnly; Secure; SameSite=Strict`; `refresh_token`: `Path=/api/v1/auth`, термін 30 днів, ті самі прапорці |
| Хеш пароля | `SELECT password_hash FROM users` | `$2a$10$…`, 60 байт (bcrypt) |
| Демо-сценарій через API | реєстрація → `POST /pets` → `POST /pets/me/actions {"action":"feed"}` двічі | `201`, `201`, `200` (ситість 100), потім `429` з `Retry-After: 300` |

## Що виправлено під час приймання

1. **FR-PET-02: стадію не було видно на екрані власного улюбленця.** API повертав `stage`, але показувала його лише картка улюбленця друга. Тепер картка показує «Кіт · яйце» (далі малюк, дитинча, підліток, дорослий).
2. Форми реєстрації, входу й створення улюбленця стирали введений текст, коли сесія чи улюбленець перезапитувались (повернення на вкладку, відкриття WebSocket). Виправлено в SCRUM-108, див. [browser-compat.md](browser-compat.md).

## Зауваження, які лишаються

1. **Демонстраційні елементи на головному екрані** — «Завдання дня», «Індекс турботи за тиждень», «Прив'язаність: рів. 8», «Декор кімнати», погода. Вони беруть дані з `web/src/features/home/demo.ts`, а не із сервера. На критерії Спринту 1 це не впливає, але на демонстрації варто сказати, що це макет.
2. **NFR-MNT-04:** ruleset гілки `main` не має правила `required_status_checks`, тож технічно PR можна злити з червоним CI. Щоб закрити критерій, у Settings → Rules → `main` треба ввімкнути «Require status checks to pass» і вибрати перевірки `Backend · lint`, `Backend · test`, `Backend · build`, `Web · typecheck`, `Web · build`, `Web · browsers (NFR-CMP-01)`.

## Висновок

Інкремент Спринту 1 відповідає специфікації. 25 із 26 критеріїв виконано, а один (вимога зеленого CI перед злиттям) закривається налаштуванням репозиторію. Демонстрацію «реєстрація → створення улюбленця → годування» підготовлено (`npm run demo`).
