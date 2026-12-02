# Тамагочі

Веб-гра з віртуальним улюбленцем: догляд з браузера або з головного екрана телефона (PWA), характер улюбленця на основі utility AI, друзі, рейтинг, обмін предметами та репліки улюбленця через LLM.

Проєкт виконується в межах дисципліни «Життєвий цикл програмного забезпечення» (КПІ ім. Ігоря Сікорського, ФІОТ).

> **Стан:** спринт 2. До інтегрованої системи спринту 1 додано фоновий процес `pet-engine` (asynq поверх Redis, повтори з експоненційною затримкою, черга невдалих задач, метрики), Web Push зі згодою гравця, налаштуваннями типів сповіщень, тихими годинами й лімітом 5 на добу, вхід через Google і GitHub (OAuth 2.0 + PKCE), rate limit і захист від перебору паролів у Redis, CSRF-захист і CSP, атомарні операції з інвентарем для обміну, stateless-API (дві репліки за Caddy) і розбиття фронтенду на чанки. Модулі `social`, `trade` (сервіс), `leaderboard`, `replica` чекають своїх спринтів; їхні методи повертають `apperr.ErrNotImplemented`.

## Стек

| Рівень | Технології |
|---|---|
| Бекенд | Go 1.26, chi, oapi-codegen + kin-openapi (валідація за OpenAPI), JWT (golang-jwt), bcrypt |
| Дані | PostgreSQL 17 (pgx/v5, sqlc, міграції goose), Redis 7 (go-redis: refresh-сесії, rate limit, pub/sub, черга asynq) |
| Фонові задачі | asynq (pet-engine), Web Push (webpush-go, VAPID), OAuth 2.0 (golang.org/x/oauth2) |
| Фронтенд | React 18, Vite, TypeScript, Tailwind, TanStack Query, Zustand, i18next, openapi-fetch + openapi-typescript |
| Інфраструктура | Docker Compose, Caddy 2 (HTTPS, HSTS), Mailpit (локальна пошта), GitHub Actions (CI і CD), GHCR, Azure (Azure for Students) |
| Спостережуваність | Prometheus, Alertmanager, Grafana, структуровані JSON-логи (`log/slog`) |
| Реальний час | WebSocket (coder/websocket) + Redis pub/sub |

## Архітектура

Модульний моноліт на Go плюс окремий процес `pet-engine`, що збирається з того самого репозиторію (документ «Архітектура програмного забезпечення», лабораторна робота №2).

Кожен модуль — окремий Go-пакет із доменними типами, портами (інтерфейсами) та сервісом. Модулі не звертаються до сховищ або сервісів напряму, а отримують залежності через інтерфейси. Конкретні реалізації створюються лише в composition root [internal/app](internal/app/app.go).

## Структура проєкту

```
tamagochi/
├── cmd/
│   ├── api/                 # точка входу HTTP-сервера
│   ├── migrate/             # застосування міграцій без запуску API
│   └── pet-engine/          # фоновий воркер asynq; підкоманди ping і vapid
├── internal/
│   ├── api/oapi/            # код, згенерований з api/openapi.yaml (oapi-codegen)
│   ├── app/                 # composition root: вибір адаптерів, роутер, воркер
│   ├── engine/              # обробники задач pet-engine, нотифікатор після COMMIT
│   ├── config/              # налаштування зі змінних середовища
│   ├── auth/                # реєстрація, вхід, JWT        (FR-AUTH)
│   ├── pets/                # улюбленець, дії, інвентар     (FR-PET)
│   ├── brain/               # utility AI та риси характеру  (FR-AI)
│   ├── social/              # друзі, блокування             (FR-SOC)
│   ├── trade/               # обмін предметами              (FR-TR)
│   ├── leaderboard/         # очки та рейтинги              (FR-LB)
│   ├── notify/              # Web Push, тихі години, ліміт  (FR-NOT)
│   ├── replica/             # репліки улюбленця через LLM   (FR-LLM)
│   ├── realtime/            # pub/sub у Redis для WebSocket (FR-SOC-04)
│   ├── queue/               # черга задач: asynq, in-memory, метрики
│   └── platform/            # спільні компоненти
│       ├── apperr/          #   категорії помилок
│       ├── clock/           #   абстракція часу
│       ├── httpx/           #   JSON, мапінг помилок, middleware автентифікації
│       ├── id/              #   генерація ідентифікаторів
│       ├── pg/              #   PostgreSQL: пул, TxManager, міграції, запити sqlc
│       ├── ratelimit/       #   лічильники з вікном (Redis / пам'ять)
│       ├── text/            #   перевірка тексту від користувача
│       └── tx/              #   TxManager і хуки після COMMIT
├── tools/modcheck/          # перевірка меж модулів у CI (NFR-SC-03)
├── api/openapi.yaml         # контракт API (NFR-MNT-01)
├── deploy/                  # Caddyfile, образ Caddy, продакшн-compose, скрипти сервера, бекапи
│   └── monitoring/          # Prometheus, правила алертів, Alertmanager, дашборди Grafana
├── web/                     # фронтенд (React + Vite + TS)
├── docker-compose.yml       # уся система однією командою (NFR-MNT-06)
├── sqlc.yaml                # конфігурація генерації коду з SQL
├── .env.example             # приклад змінних середовища
├── .gitignore
├── LICENSE
└── Makefile
```

### Основні класи та їх відповідальність

| Модуль | Тип | Відповідальність | Стан |
|---|---|---|---|
| auth | `User` | дані облікового запису | ✅ |
| auth | `Service` | `Register`, `Login`, `Refresh`, `RequestPasswordReset`, `ResetPassword`, `UpdateProfile`, `DeleteAccount` | ✅ |
| auth | `UserRepository`, `VerificationRepository`, `PasswordResetRepository`, `RefreshStore`, `PasswordHasher`, `TokenIssuer`, `Mailer` | порти | ✅ + PostgreSQL, Redis, bcrypt, JWT, SMTP та in-memory адаптери |
| pets | `Pet` | `Recompute` (ліниве обчислення), `Apply`, `CooldownLeft` | ✅ |
| pets | `ActionRule` / `StatRule` | правила дій (кулдаун, ефект, предмет, очки) | ✅ |
| pets | `Inventory`, `Item`, `Catalog` | інвентар, каталог предметів, щоденна нагорода | ✅ |
| pets | `Stage` | стадія розвитку за віком улюбленця | ✅ |
| pets | `Service` | `Create`, `Get`, `Perform`, `ClaimDailyReward` у транзакції | ✅ |
| pets | `PetRepository`, `InventoryRepository`, `Decider` | порти | ✅ + PostgreSQL (`PgPetRepository`, `PgInventoryRepository`) та in-memory адаптери |
| platform/pg | `TxManager` | транзакція pgx у контексті; репозиторії приєднуються до неї | ✅ |
| brain | `UtilityBrain`, `Consideration` (+ 4 реалізації), `Traits` | вибір поведінки, детермінізм через seed | ✅ |
| brain | `HungerConsideration`, `BoredomConsideration`, `TirednessConsideration`, `DirtConsideration` | кожен фактор поєднує показник, криву відгуку та ваги рис (голод: ситість, ненажера, настрій; нудьга: настрій, енергія, грайливий, сором'язливий; втома: енергія, лінивий, грайливий); пакет не залежить від HTTP і БД | ✅ |
| pets | `Service.Desire`, поле `behavior` у `Pet` | поточне бажання улюбленця від `UtilityBrain.Decide` у REST і WebSocket `pet.updated`; підказка в кімнаті | ✅ |
| brain | `UtilityBrain.Evaluate`, `Decision`, `Input.Seed` | відтворюваний вибір: ГВЧ (PCG) засівається з `BRAIN_SEED` (типово 42) і хешу seed улюбленця (FNV від його id) та округлених показників і рис, тож однакові входи завжди дають однакову поведінку й однакові оцінки, а різні улюбленці з однаковими показниками можуть поводитися по-різному | ✅ |
| brain | `Traits.Drift` | риси задаються при створенні й повільно дрейфують після кожної дії догляду: гра → грайливий, сон → лінивий, годування ситого → ненажера, занедбаність (показник < 20) → сором'язливий; крок 0.02, межі 0–1 | ✅ |
| trade | `Offer` | пропозиція обміну та її стани | ✅ |
| trade | `Service`, `IdempotencyStore` | сценарії обміну | заглушки |
| pets | `Service.ReserveItems`, `ReleaseItems`, `ExchangeItems` | реалізація `trade.InventoryPort`: атомарно, з блокуванням інвентарів у сталому порядку | ✅ |
| social | `Relation`, `Service`, `Repository`, `UserDirectory`, `PetDirectory` | пошук гравців, запити в друзі, список друзів, приватність улюбленця, блокування | ✅ + PostgreSQL та in-memory адаптери |
| leaderboard | `Service`, `Store` (`RedisStore`, `MemoryStore`), `PlayerDirectory`, `FriendLister`, `Handler` | очки догляду, глобальний рейтинг (топ-100 + моя позиція), рейтинг серед друзів | ✅ + Redis та in-memory адаптери |
| notify | `Service`, `Preferences`, `SubscriptionStore`, `PreferenceStore`, `Sender` | підписки, типи, тихі години, ліміт 5/добу, видалення підписки на 410 | ✅ + PostgreSQL, Redis, Web Push та in-memory адаптери |
| auth | `OAuthProvider`, `IdentityRepository`, `LoginGuard` | вхід через Google/GitHub, 5 невдалих входів за 15 хв | ✅ |
| engine | `Engine`, `Notifier` | задачі `system:ping`, `pet:low-stat-check`, `notify:send`; постановка в чергу після COMMIT | ✅ |
| replica | `Service`, `Provider` (LLMProvider), `Cache`, `Quota`, `Templates` | репліки через LLM | заглушки |
| realtime | `Broker`, `RedisBroker`, `MemoryBroker`, `Hub`, `Handler`, `AccessChecker` | WebSocket `/api/v1/ws`: канали `pet:{ownerId}`, доступ — власник або друг, події між репліками через Redis | ✅ |
| queue | `Task`, `AsynqEnqueuer`, `Worker`, `Memory`, `Metrics` | фонові задачі | ✅ |

### Принципи SOLID у коді

- **S — єдина відповідальність.** `User` містить лише дані облікового запису, а ігрові дані зберігаються в `pets`. `Pet` відповідає за свій стан, `Service` — за сценарій використання, `Handler` — лише за HTTP.
- **O — відкритість/закритість.** Нова дія додається новим `ActionRule` у `DefaultRules()` без змін `Pet` і `Service`. Новий фактор поведінки додається новою реалізацією `Consideration` без змін `UtilityBrain`.
- **L — підстановка Лісков.** Будь-яка реалізація порту (`MemoryPetRepository` або `PgPetRepository`, `MemoryRefreshStore` або `RedisRefreshStore`) підставляється в сервіс без зміни його поведінки.
- **I — розділення інтерфейсів.** Порти вузькі: `Decider` має один метод, `TokenVerifier` у middleware — лише перевірку токена. `trade` бачить інвентар лише через `InventoryPort`, а не весь сервіс `pets`.
- **D — інверсія залежностей.** Сервіси залежать від абстракцій (`PetRepository`, `tx.Manager`, `clock.Clock`, `LLMProvider`). Конкретні адаптери підставляються в [internal/app](internal/app/app.go).

## Точки інтеграції

```
Браузер (PWA)  ──HTTPS──▶  Caddy  ──/api/*, /healthz──▶  Go API  ──▶  PostgreSQL  (користувачі, улюбленці, інвентар)
     ▲                       │                              │
     └── статика web/dist ◀──┘        (2 репліки)           ├──▶  Redis       (сесії, rate limit, pub/sub, черга)
                                                            ├──▶  SMTP        (листи підтвердження і скидання пароля; локально Mailpit)
                                                            └──▶  Google / GitHub (OAuth)
                         Redis (asynq) ──▶ pet-engine ──▶ PostgreSQL; ──▶ Web Push (FCM, Mozilla, Apple)
```

| Межа | Як взаємодіють | Де в коді |
|---|---|---|
| Фронтенд ↔ API | REST/JSON за контрактом [api/openapi.yaml](api/openapi.yaml). TS-типи генеруються з контракту ([web/src/api/schema.d.ts](web/src/api/schema.d.ts)), запити йдуть через `openapi-fetch` з `credentials: "include"`. На 401 клієнт сам викликає `/auth/refresh` і повторює запит | [web/src/api/client.ts](web/src/api/client.ts) |
| Caddy ↔ API | Caddy завершує TLS, віддає зібраний фронтенд і проксіює `/api/*` та `/healthz` на `api:8080` усередині мережі Compose | [deploy/Caddyfile](deploy/Caddyfile) |
| API: контракт | Маршрути беруться з `oapi.ServerInterface`, згенерованого з контракту. Кожен запит спершу проходить JWT-middleware (публічні операції визначаються за `security: []` у специфікації), потім валідацію за схемою (400 з поясненням) | [internal/app/app.go](internal/app/app.go), [internal/platform/httpx/openapi.go](internal/platform/httpx/openapi.go) |
| API ↔ PostgreSQL | pgx-пул; типобезпечні запити згенеровані sqlc з [internal/platform/pg/queries](internal/platform/pg/queries). `pg.TxManager` кладе транзакцію в контекст, а дія над улюбленцем блокує його рядок через `SELECT … FOR UPDATE` | [internal/platform/pg](internal/platform/pg), [internal/pets/postgres.go](internal/pets/postgres.go), [internal/auth/postgres.go](internal/auth/postgres.go) |
| API ↔ Redis | Refresh-сесії: кожен токен має запис з TTL, а Lua-скрипти атомарно позначають використання й відкликають усю сесію при повторному використанні токена | [internal/auth/refresh_redis.go](internal/auth/refresh_redis.go) |
| API → pet-engine | API ставить задачі в asynq (Redis): перевірку показника на момент перетину 20 і push про друзів/обміни лише після COMMIT транзакції. Воркер повторює задачу до 5 спроб із затримкою 10 с × 2ⁿ, далі вона потрапляє в архів (чергу невдалих). Метрики — `GET :9090/metrics` | [internal/engine](internal/engine), [internal/queue](internal/queue), [internal/platform/tx/tx.go](internal/platform/tx/tx.go) |
| pet-engine ↔ Web Push | Повідомлення шифруються й підписуються VAPID; відповідь 404/410 видаляє підписку | [internal/notify/webpush.go](internal/notify/webpush.go), [web/public/sw.js](web/public/sw.js) |
| API ↔ Google/GitHub | Authorization Code + PKCE; `state` і verifier лежать у підписаному HMAC cookie, тож будь-яка репліка завершує вхід | [internal/auth/oauth.go](internal/auth/oauth.go), [internal/auth/oauth_handler.go](internal/auth/oauth_handler.go) |
| API ↔ SMTP | Після реєстрації надсилається лист із посиланням `PUBLIC_URL/api/v1/auth/verify?token=…`, на запит скидання пароля — лист із посиланням `PUBLIC_URL/#reset=…`; без `SMTP_ADDR` посилання пишеться в лог | [internal/auth/mail.go](internal/auth/mail.go) |

Адаптери обирає лише composition root ([internal/app](internal/app/app.go)): з `DATABASE_URL` використовується PostgreSQL, з `REDIS_URL` — Redis, без них дані зберігаються в пам'яті процесу. Код модулів від цього вибору не залежить.

### Схема БД

Створюється міграціями з [internal/platform/pg/migrations](internal/platform/pg/migrations).

```mermaid
erDiagram
    users ||--o| pets : "має одного"
    users ||--o{ email_verifications : "підтверджує"
    users ||--o{ password_resets : "скидає пароль"
    users ||--o| inventories : "має"
    pets ||--|{ pet_traits : "характер"
    inventories ||--o{ inventory_items : "містить"
    items ||--o{ inventory_items : "предмет"
    users ||--o{ user_identities : "входить через"
    users ||--o{ push_subscriptions : "отримує"
    users ||--o| notification_preferences : "налаштовує"
    users ||--o{ friendships : "дружить / блокує"
    users ||--o{ trade_offers : "пропонує / отримує обмін"
    users ||--o{ trade_idempotency_keys : "приймає обмін з ключем"

    users { text id PK; text email UK; text nickname UK; bytea password_hash; bool email_verified; timestamptz created_at; text avatar }
    email_verifications { text token_hash PK; text user_id FK; timestamptz expires_at }
    password_resets { text token_hash PK; text user_id FK; timestamptz expires_at }
    pets { text id PK; text owner_id FK,UK; text name; text appearance; float satiety; float mood; float energy; float cleanliness; timestamptz born_at; timestamptz updated_at; jsonb last_actions }
    pet_traits { text pet_id PK,FK; text trait PK; float weight }
    items { text id PK; text name; text kind }
    inventories { text owner_id PK,FK; timestamptz daily_reward_at }
    inventory_items { text owner_id PK,FK; text item_id PK,FK; int quantity }
    user_identities { text provider PK; text subject PK; text user_id FK; timestamptz created_at }
    push_subscriptions { text endpoint PK; text user_id FK; text p256dh; text auth; timestamptz created_at }
    notification_preferences { text user_id PK,FK; text_array disabled_kinds; bool quiet_enabled; int quiet_from; int quiet_to; text timezone; text lang }
    friendships { text from_user PK,FK; text to_user PK,FK; text status; timestamptz created_at }
    trade_offers { text id PK; text from_user FK; text to_user FK; jsonb give; jsonb want; text status; text fail_reason; timestamptz created_at; timestamptz expires_at; timestamptz closed_at }
    trade_idempotency_keys { text user_id PK,FK; text key PK; text offer_id; timestamptz created_at }
```

Показники улюбленця мають `CHECK (… BETWEEN 0 AND 100)`, кількість предметів — `CHECK (quantity > 0)`, email і нікнейм (без урахування регістру) — унікальні індекси. У `friendships` одна пара гравців — один рядок (унікальний індекс на `LEAST/GREATEST`), `status` — `pending`, `accepted` або `blocked` (тоді `from_user` — той, хто заблокував).

## Запуск інтегрованої системи

### Однією командою (Docker Compose)

Потрібен лише Docker з Compose v2. Після клонування репозиторію:

```bash
docker compose up --build
```

| Сервіс | Що робить | Адреса з хоста |
|---|---|---|
| `caddy` | HTTPS, HSTS, статика фронтенду, проксі на API | https://localhost:8443 (http://localhost:8080 перенаправляє на HTTPS) |
| `api` | Go API, дві репліки (`API_REPLICAS`); під час старту застосовує міграції | лише всередині мережі Compose |
| `pet-engine` | воркер asynq: перевірка показників, push-сповіщення | метрики http://localhost:9090/metrics |
| `postgres` | PostgreSQL 17, том `pgdata` | — |
| `redis` | Redis 7, том `redisdata` | — |
| `mailpit` | приймає листи від API і показує їх у вебінтерфейсі | http://localhost:8025 |
| `prometheus` | збирає метрики `api` і `pet-engine`, перевіряє правила алертів | http://localhost:9092 |
| `alertmanager` | надсилає алерти (локально — листом у Mailpit) | http://localhost:9093 |
| `grafana` | дашборди «Tamagochi · API» і «Tamagochi · pet-engine» | http://localhost:3000 (перегляд без входу; admin / admin) |

Коли все готово, сервіс `ready` друкує адресу застосунку. Усі змінні мають значення за замовчуванням, тож `.env` для першого запуску не потрібен. Щоб змінити порти, секрети чи домен, скопіюйте [.env.example](.env.example) у `.env`.

```bash
docker compose down        # зупинити
docker compose down -v     # зупинити й видалити дані postgres/redis
```

**HTTPS локально.** Для `localhost` Caddy випускає сертифікат власним CA, тож браузер спершу попередить про недовірений сертифікат. Можна прийняти виняток або довірити кореневий сертифікат CA Caddy: скопіюйте його командою `docker compose cp caddy:/data/caddy/pki/authorities/local/root.crt ./caddy-root.crt` та імпортуйте в сховище довірених сертифікатів системи чи браузера. Для продакшну задайте `SITE_ADDRESS=ваш.домен`, `TLS_ISSUER=ваш@email` і `PUBLIC_URL=https://ваш.домен`, а також відкрийте порти 80/443: Caddy сам отримає сертифікат Let's Encrypt.

**Міграції.** API застосовує нові міграції під час кожного старту (`MIGRATE_ON_START=true`), тож порожня БД сама доходить до актуальної схеми. Advisory lock не дає двом екземплярам API мігрувати одночасно. Окремо, без запуску API: `DATABASE_URL=… make migrate`. Нова зміна схеми оформлюється новим файлом `internal/platform/pg/migrations/0000N_назва.sql` із секціями `-- +goose Up` / `-- +goose Down`; міграції, які вже потрапили в `main`, не редагуються.

**Web Push.** Згенеруйте пару ключів VAPID (`make vapid`) і покладіть `VAPID_PUBLIC_KEY`/`VAPID_PRIVATE_KEY` у `.env`: ключі мають бути однакові в `api` і `pet-engine`. Без них push вимкнено (`GET /notifications/push-key` повертає `enabled: false`). Лише при запуску без Redis API створює тимчасові ключі сам.

**OAuth.** Задайте `GOOGLE_CLIENT_ID`/`GOOGLE_CLIENT_SECRET` і `GITHUB_CLIENT_ID`/`GITHUB_CLIENT_SECRET`; redirect URI у консолі провайдера — `PUBLIC_URL/api/v1/auth/oauth/google/callback` і `…/github/callback`. Кнопки з'являються на формі входу лише для налаштованих провайдерів.

**Перевірка pet-engine.** `docker compose exec pet-engine pet-engine ping` ставить тестову задачу; після неї `curl -s localhost:9090/metrics` показує `pet_engine_tasks_total{task="system:ping",outcome="succeeded"} 1`.

Приклад запитів (`-k` через локальний сертифікат; мутуючі запити з чужим `Origin` відхиляються, тож додайте свій):

```bash
B=https://localhost:8443/api/v1
alias curl='curl -H Origin:https://localhost:8443'
curl -k -X POST $B/auth/register -H 'Content-Type: application/json' -d '{"email":"a@b.co","password":"secret123","nickname":"misha"}'
# лист із посиланням підтвердження — на http://localhost:8025
curl -k -X POST $B/auth/password/forgot -H 'Content-Type: application/json' -d '{"email":"a@b.co"}'   # 202; лист зі скиданням — у Mailpit
curl -k -c jar -X POST $B/auth/login -H 'Content-Type: application/json' -d '{"email":"a@b.co","password":"secret123"}'
curl -k -b jar -X POST $B/pets -H 'Content-Type: application/json' -d '{"name":"Bublyk","appearance":"cat"}'
curl -k -b jar -X POST $B/pets/me/actions -H 'Content-Type: application/json' -d '{"action":"feed"}'
curl -k -b jar -X POST $B/inventory/daily-reward
```

### Локально без Docker

Потрібні Go 1.26+ і Node.js 22+ (як у CI).

```bash
# бекенд на http://localhost:8080
go run ./cmd/api

# фронтенд на http://localhost:5173 (проксіює /api на :8080)
cd web
npm ci
npm run dev
```

Без `DATABASE_URL` і `REDIS_URL` API працює з даними в пам'яті (зручно для швидкої перевірки, але дані зникають після перезапуску), а посилання для підтвердження email пише в лог. Щоб працювати з реальними сховищами, передайте адреси власних екземплярів PostgreSQL, Redis і SMTP (у `docker-compose.yml` вони не публікують порти на хост):

```bash
export DATABASE_URL='postgres://tamagochi:tamagochi@localhost:5432/tamagochi?sslmode=disable'
export REDIS_URL='redis://localhost:6379/0'
export SMTP_ADDR='localhost:1025'   # необов'язково
go run ./cmd/api                    # міграції застосуються під час старту
```

### Команди `make`

| Команда | Дія |
|---|---|
| `make up` / `make down` | `docker compose up --build` / `docker compose down` |
| `make run` | запустити API на :8080 |
| `make run-engine` | запустити `pet-engine` (потрібні `DATABASE_URL` і `REDIS_URL`) |
| `make ping` | поставити тестову задачу `system:ping` |
| `make vapid` | згенерувати пару ключів VAPID |
| `make migrate` | застосувати міграції до `DATABASE_URL` |
| `make web` | запустити фронтенд на :5173 |
| `make build` | зібрати бінарні файли (`api`, `migrate`, `pet-engine`) у `bin/` |
| `make lint` | `gofmt`, `go vet` і перевірка меж модулів (`make modcheck`) |
| `make generate` | перегенерувати код з контрактів: OpenAPI → Go-сервер і TS-клієнт, SQL → Go (sqlc у Docker) |
| `make deps-update` | оновити Go- і npm-залежності до останніх сумісних версій |

## Управління залежностями

| Частина | Маніфест і lock-файл | Версія середовища |
|---|---|---|
| Бекенд | [go.mod](go.mod) і [go.sum](go.sum): точні версії модулів і їхні контрольні суми | Go 1.26 (директива `go` у `go.mod`; її ж читає CI через `go-version-file`) |
| Інструменти бекенду | `oapi-codegen` закріплено директивою `tool` у `go.mod` і запускається через `go tool`, тож у всіх однакова версія без глобального встановлення. `sqlc` запускається з образу `sqlc/sqlc:1.31.1` (йому потрібен cgo) | — |
| Фронтенд | [web/package.json](web/package.json) і [web/package-lock.json](web/package-lock.json) | Node.js 22 (CI і `deploy/caddy.Dockerfile`) |
| Образи | `golang:1.26-alpine`, `node:22-alpine`, `caddy:2-alpine`, `postgres:17-alpine`, `redis:7-alpine`, `axllent/mailpit` | — |

Правила:

- Встановлення повторюване: `go mod download` і `npm ci` беруть точні версії з `go.sum` і `package-lock.json`. Так само працюють Docker-збірка та CI.
- Нова Go-залежність: `go get модуль@версія`, потім `go mod tidy`. Нова npm-залежність: `npm install пакет` у `web/`. Зміни `go.mod`/`go.sum` чи `package.json`/`package-lock.json` комітяться разом з кодом, що їх використовує.
- Оновлення: `make deps-update` (або точково `go get -u модуль`, `npm update пакет`), далі `go build ./... && go test ./...` і `npm run build`, і все це окремим pull request.
- Після зміни [api/openapi.yaml](api/openapi.yaml) або SQL-запитів виконайте `make generate` і закомітьте згенеровані файли (`internal/api/oapi/api.gen.go`, `web/src/api/schema.d.ts`, `internal/platform/pg/pgdb`).
- Секрети (`JWT_SECRET`, паролі БД і SMTP) передаються лише змінними середовища. `.env` у `.gitignore`, у репозиторії є тільки [.env.example](.env.example).

## Функціональні вимоги спринту 1

| Вимога | Стан | Де в коді | Як перевірити |
|---|---|---|---|
| FR-AUTH-01 Реєстрація за email і паролем | ✅ | [internal/auth/service.go](internal/auth/service.go) `Register`, `VerifyEmail`; [internal/auth/mail.go](internal/auth/mail.go) | `POST /auth/register`: пароль < 8 символів дає 400, дублікат email дає 409 `email already registered`. Лист з'являється в Mailpit; перехід за посиланням робить `emailVerified: true` у `GET /me`, а повторний перехід перенаправляє на `?verified=0` |
| FR-AUTH-03 Вхід, вихід, автоматичне оновлення сесії | ✅ | [internal/auth/handler.go](internal/auth/handler.go), [web/src/api/client.ts](web/src/api/client.ts) | Після входу в DevTools видно cookie `access_token`/`refresh_token` (httpOnly). Коли access-токен спливає, клієнт сам викликає `/auth/refresh`. `POST /auth/logout` очищає cookie |
| FR-PET-01 Створення улюбленця | ✅ | [internal/pets/pet.go](internal/pets/pet.go) `NewPet`, [internal/pets/service.go](internal/pets/service.go) `Create` | `POST /pets`: ім'я з 1 символу дає 400, другий улюбленець дає 409 |
| FR-PET-02 Показники 0–100 і стадія | ✅ | [internal/pets/stats.go](internal/pets/stats.go) `clamp`, [internal/pets/stage.go](internal/pets/stage.go) | `GET /pets/me` повертає `stats` (0–100) і `stage`: `egg` → `baby` (10 хв) → `child` (1 доба) → `teen` (3 доби) → `adult` (7 діб). У БД межі захищає `CHECK` |
| FR-PET-03 Дії догляду з перевіркою на сервері | ✅ | [internal/pets/service.go](internal/pets/service.go) `Perform`, [internal/pets/postgres.go](internal/pets/postgres.go) `ByOwnerForUpdate` | `POST /pets/me/actions {"action":"feed"}`: клієнт надсилає лише тип дії, сервер у транзакції з `FOR UPDATE` перераховує стан і повертає новий. Невідома дія дає 400 |
| FR-PET-04 Ліниве обчислення стану | ✅ | [internal/pets/pet.go](internal/pets/pet.go) `Recompute` | Після паузи `GET /pets/me` показує менші показники, хоча фонового процесу немає |
| FR-PET-05 Кулдауни | ✅ | [internal/pets/action.go](internal/pets/action.go) `DefaultRules`, `Pet.CooldownLeft` | Друге годування протягом 5 хв дає 429 із заголовком `Retry-After`; `cooldowns` у `GET /pets/me` |
| FR-PET-06 Інвентар і щоденна нагорода | ✅ | [internal/pets/inventory.go](internal/pets/inventory.go), [web/src/components/Backpack.tsx](web/src/components/Backpack.tsx) | `wash` списує мило; без мила відповідь 409. `POST /inventory/daily-reward` вдруге за добу (UTC) дає 429 з `Retry-After`; `dailyRewardIn` у `GET /inventory`. У UI це кнопка в наплічнику |
| FR-PET-07 Анімація за станом і дією | ✅ | [web/src/components/PetFigure.tsx](web/src/components/PetFigure.tsx), [web/src/styles.css](web/src/styles.css) | 4 стани (радіє, голодний, сонний, брудний) і анімація дії; з увімкненим `prefers-reduced-motion` анімація вимикається |
| FR-PET-09 Улюбленець не помирає | ✅ | [internal/pets/stats.go](internal/pets/stats.go), [internal/pets/pet.go](internal/pets/pet.go) | Після довгої відсутності показники опускаються до 0, але не нижче, і дії догляду їх відновлюють |

## Нефункціональні вимоги спринту 1

| Вимога | Як виконано | Чим підтверджено |
|---|---|---|
| NFR-SEC-01 HTTPS (TLS 1.2+) з HSTS | Caddy приймає лише TLS 1.2 і 1.3, HTTP перенаправляє 308 на HTTPS, додає `Strict-Transport-Security: max-age=31536000; includeSubDomains` | [deploy/Caddyfile](deploy/Caddyfile); `curl -I http://localhost:8080` дає 308 на https; `curl -skI https://localhost:8443` показує HSTS; `curl -sk --tls-max 1.1 https://localhost:8443` не встановлює з'єднання |
| NFR-SEC-02 Паролі лише як хеш | bcrypt; довжина пароля до 72 байт (обмеження bcrypt) | [internal/auth/adapters.go](internal/auth/adapters.go) `BcryptHasher`; `SELECT password_hash FROM users` показує хеш `$2a$…` |
| NFR-SEC-03 JWT у cookie; access ≤ 15 хв, refresh ≤ 30 днів з ротацією | Cookie `HttpOnly`, `Secure` (за HTTPS), `SameSite=Strict`; refresh-cookie лише для `/api/v1/auth`. Кожен refresh видає новий токен, а повторне використання старого відкликає всю сесію (Redis). `config.Load` не приймає TTL понад ліміти | [internal/auth/handler.go](internal/auth/handler.go), [internal/auth/refresh_redis.go](internal/auth/refresh_redis.go), [internal/config/config.go](internal/config/config.go); `document.cookie` у браузері не бачить токенів |
| NFR-SEC-06 Секрети в змінних середовища | Конфігурація лише з env; поза `APP_ENV=dev` API не стартує без `JWT_SECRET` | [.env.example](.env.example), [internal/config/config.go](internal/config/config.go); `.env` у `.gitignore` |
| NFR-USA-01 Адаптивний інтерфейс 360 px – десктоп | Mobile-first верстка на Tailwind | DevTools → режим пристрою 360 px і десктоп |
| NFR-MNT-01 OpenAPI як єдине джерело контракту | З [api/openapi.yaml](api/openapi.yaml) генеруються `oapi.ServerInterface` (Go) і TS-типи; запити перевіряються за специфікацією | `make generate-api`; нова операція в специфікації не скомпілюється, доки її не реалізовано в `app.Server`; невалідне тіло дає 400 з поясненням |
| NFR-MNT-02 Версійовані міграції goose, що застосовуються автоматично | Міграції вбудовані в бінарник і застосовуються під час старту API; є `cmd/migrate` | `docker compose up` на порожніх томах: у лозі `api` видно `migration applied` для кожної версії і `database schema is up to date` |
| NFR-MNT-04 CI: лінтер, тести, збірка на кожен PR | GitHub Actions: `gofmt`, `go vet`, `go test -race`, збірка бекенду, typecheck і збірка фронтенду | [.github/workflows/ci.yml](.github/workflows/ci.yml); branch protection на `main` |
| NFR-MNT-06 Локальне середовище однією командою | Compose: `api`, `postgres`, `redis`, `caddy`, `mailpit` з healthcheck-ами й залежностями | `docker compose up --build` після клонування |

## Вимоги спринту 2

| Вимога | Як виконано | Як перевірити |
|---|---|---|
| ARCH Каркас pet-engine (SCRUM-52) | Окремий процес [cmd/pet-engine](cmd/pet-engine/main.go) з воркером asynq на спільному Redis, черги `critical` (push) і `default`, метрики й `healthz` на `:9090` | `make ping` або `docker compose exec pet-engine pet-engine ping`, потім `/metrics` |
| FR-AUTH-02 Вхід через Google і GitHub (SCRUM-53) | Перший вхід створює акаунт (email уже підтверджений, нікнейм з логіна), повторний входить в існуючий; акаунт з тим самим підтвердженим email прив'язується. Помилка провайдера чи відмова користувача повертає на `/?oauth=error|denied|no_email` з повідомленням на формі | `GET /auth/providers`; кнопки на формі входу |
| FR-NOT-01 Підписка/відписка web push (SCRUM-54) | Підписка лише після `Notification.requestPermission()` у налаштуваннях щоденника; `POST`/`DELETE /notifications/subscriptions`; 404/410 від push-сервісу видаляє підписку | Перемикач «Сповіщення» в щоденнику; таблиця `push_subscriptions` |
| FR-NOT-02 Push, коли показник < 20 (SCRUM-55) | Після кожної дії API планує задачу на момент перетину порогу (`Pet.TimeToThreshold`); воркер перевіряє версію улюбленця, перераховує стан і надсилає push, лише якщо показник справді нижчий, інакше переплановує | Після створення улюбленця в `asynq:{default}:scheduled` з'являється задача `lowstat:…` |
| NFR-PERF-02 LCP ≤ 2,5 с, JS ≤ 300 КБ gzip (SCRUM-57) | Сторінки магазину, ігор, щоденника й форма входу вантажаться ліниво; vendor-код розбито на чанки `react`, `query`, `i18n` | `npm run build && npm run size` (≈ 92 КБ gzip, перевіряється в CI); Lighthouse у DevTools |
| NFR-REL-05 Атомарність інвентаря й обміну (SCRUM-58) | `ReserveItems`, `ReleaseItems`, `ExchangeItems` виконуються в одній транзакції з `SELECT … FOR UPDATE`; інвентарі блокуються в порядку id власника (без взаємних блокувань); перевірка кількості перед будь-якою зміною | [internal/pets/service.go](internal/pets/service.go) |
| NFR-SEC-04 Rate limit (SCRUM-59) | 60 запитів/хв на користувача (або IP), 5 невдалих входів за 15 хв на email; лічильники в Redis; 429 з `Retry-After` і `X-RateLimit-*` | 61-й запит за хвилину або 6-й невірний пароль дає 429 |
| NFR-SEC-05 Валідація, SQL-ін'єкції, XSS, CSRF (SCRUM-60) | Усі запити перевіряються за OpenAPI (типи, довжини, шаблони, `Content-Type`), текст без керівних символів; лише параметризовані запити sqlc; CSP і `X-Frame-Options` у Caddy та API; мутуючі запити з чужим `Origin` або `Sec-Fetch-Site: cross-site` дають 403, cookie `SameSite=Strict` | `curl -X POST … -H Origin:https://evil.example` → 403 |
| FR-NOT-03 Push про друзів і обміни (SCRUM-62) | `engine.Notifier` реалізує `social.Notifier` і `trade.Notifier` та ставить `notify:send` через `tx.AfterCommit`, тобто лише після успішного COMMIT. Сценарії друзів і обмінів підключать його у своїх спринтах | [internal/engine/notifier.go](internal/engine/notifier.go) |
| FR-NOT-04 Типи сповіщень і тихі години (SCRUM-63) | `GET`/`PUT /notifications/preferences`; тихі години в часовому поясі гравця, зокрема через північ | У тихі години воркер пише `result: quiet_hours` і нічого не надсилає |
| FR-NOT-05 Не більше 5 push на добу (SCRUM-64) | Лічильник `notify:daily:<user>:<дата в поясі гравця>` у Redis; 6-й push пропускається (`daily_limit`); лічильник збільшується лише після доставки, тож невдала спроба (push-сервіс недоступний) ліміт не витрачає | Ключ `notify:daily:*` у Redis |
| NFR-SC-02 Stateless API (SCRUM-65) | Сесії, rate limit, pub/sub, OAuth-state і черга — у Redis/cookie; поза `dev` API не стартує без `DATABASE_URL` і `REDIS_URL`; Compose запускає 2 репліки, Caddy розподіляє запити (`dynamic a`, round robin) | Зупиніть одну репліку (`docker stop tamagochi-api-1`): `GET /me` і `/auth/refresh` працюють далі |
| NFR-REL-04 Повтори до 5 разів (SCRUM-68) | 5 спроб із затримкою 10 с, 20 с, 40 с, 80 с; після п'ятої невдачі задача в архіві asynq (`asynq:{…}:archived`), метрика `outcome="dead"` | Підписка з недоступним endpoint: у лозі pet-engine `attempt=1…4`, потім `task moved to dead queue` |

## Вимоги спринту 3

| Вимога | Як виконано | Як перевірити |
|---|---|---|
| FR-AUTH-04 Скидання пароля за посиланням з листа | Див. розділ нижче | `go test ./internal/auth -run Reset`; сценарій через Mailpit |
| FR-SOC-05 Приватність улюбленця й блокування гравців | Див. розділ нижче | `go test ./internal/social`; недруг отримує 403 на `GET /players/{id}/pet` |
| FR-SOC-04 Перегляд улюбленця друга в реальному часі (WebSocket) | Див. розділ нижче | `go test ./internal/realtime` (≤ 1 с, недруг — відмова, відписка після розриву дружби); 👁 біля друга |
| FR-AUTH-05 Зміна нікнейма й аватара, видалення облікового запису | Див. розділ нижче | `go test ./internal/auth -run 'Profile\|Nickname\|Avatar\|Delete'`; «Профіль» у щоденнику |
| NFR-REL-01 Доступність ≥ 99,5 % на місяць | Див. розділ «Моніторинг доступності» в «Деплої» | Actions → Uptime; issue з міткою `incident`; щомісячний звіт |
| NFR-MNT-05 Prometheus + Grafana + структуровані логи; алерт при 5xx > 5 % за 5 хв | Див. розділ «Моніторинг і логи» | дашборди в Grafana; сценарій перевірки алерту нижче |
| NFR-USA-03 Основні дії ≤ 2 натискання з головного екрана | Див. розділ «UX: основні дії за 2 натискання» | UX-сценарій нижче, на 360 px і десктопі |
| NFR-USA-04 Контрастність WCAG 2.1 AA, `prefers-reduced-motion` | Див. розділ «Доступність» | `npm run contrast` (у CI); емуляція в DevTools |
| NFR-REL-02 Щоденний бекап PostgreSQL | Див. розділ «Бекапи БД» у «Деплої» | `docker compose ps backup`; `restore.sh` |

### Скидання пароля (FR-AUTH-04)

Сценарій: «Забули пароль?» на формі входу → email → лист із посиланням `PUBLIC_URL/#reset=<токен>` → форма «Новий пароль» (з повтором) → вхід з новим паролем.

| | |
|---|---|
| API | `POST /auth/password/forgot {email}` → завжди 202; `POST /auth/password/reset {token, password}` → 204 або 400 |
| Термін дії | 1 година (`PasswordResetTTL`); прострочене посилання дає 400 «reset link is invalid or expired» |
| Одноразовість | токен видаляється під час використання (`DELETE … RETURNING`); після зміни пароля анулюються й усі інші посилання гравця |
| Зберігання | токен — 128 біт із `crypto/rand`; у таблиці `password_resets` лише його SHA-256, тож витік БД не дає скинути пароль |
| Без перебору акаунтів | відповідь і повідомлення однакові для зареєстрованого й невідомого email |
| Без спаму | не частіше одного листа на хвилину для гравця (`PasswordResetCooldown`) плюс загальний rate limit 60/хв |
| Токен не в логах | токен у фрагменті `#`: браузер не надсилає його на сервер і в `Referer`; фронтенд одразу прибирає його з адресного рядка |
| Побічні ефекти | закороткий пароль відхиляється до використання токена (посилання не «згорає»); успішне скидання підтверджує email і знімає блокування після 5 невдалих входів |

Код: [internal/auth/password_reset.go](internal/auth/password_reset.go), міграція [00006_password_resets.sql](internal/platform/pg/migrations/00006_password_resets.sql), форми в [web/src/features/auth/AuthForm.tsx](web/src/features/auth/AuthForm.tsx).

Перевірка локально: `docker compose up --build` → https://localhost:8443 → «Забули пароль?» → лист у Mailpit (http://localhost:8025) → посилання → новий пароль → вхід. Повторне відкриття того самого посилання показує «Посилання для скидання недійсне або застаріло». Тести: `go test ./internal/auth -run Reset` (одноразовість, межа 1 години, короткий пароль, невідомий email, обмеження частоти листів).

Обмеження: уже відкриті сесії на інших пристроях після скидання не завершуються (access-токен живе до 15 хв, refresh — до виходу); примусовий вихід з усіх пристроїв — окрема задача.

### Приватність улюбленця й блокування (FR-SOC-05)

Улюбленця гравця бачать лише він сам і його друзі. Усі інші отримують **403** — і недруг, і той, чий запит ще не прийнято, і заблокований, і неіснуючий гравець (однакова відповідь не розкриває, хто є в грі).

| API | Відповідь |
|---|---|
| `GET /players/{userId}/pet` | 200 — свій або друга; 403 — усім іншим; 404 — у друга ще немає улюбленця |
| `PUT /players/{userId}/block` | 204; повторне блокування нічого не змінює; 400 — себе; 404 — немає такого гравця |
| `DELETE /players/{userId}/block` | 204; 404 — цього гравця ви не блокували |
| `GET /players/blocked` | список заблокованих вами (новіші першими) |

Що робить блокування: дружба й запити між гравцями видаляються (один рядок `friendships` стає `blocked`, `from_user` — хто заблокував, одним `INSERT … ON CONFLICT DO UPDATE`); заблокований не може надіслати запит (409 «cannot send a friend request», без згадки про блокування) і не бачить улюбленця; зі списку друзів (`GET /friends`) він теж зникає, а WebSocket і так віддає кожному лише події власного улюбленця. Розблокування не повертає дружбу: потрібен новий запит. Якщо пару вже заблокував інший гравець, зустрічне блокування нічого не змінює — контакту й так немає.

В інтерфейсі: кнопка 🚫 біля друга і біля вхідного запиту (з підтвердженням), розділ «Заблоковані» в панелі друзів з кнопкою «Розблокувати».

Код: [internal/social/social.go](internal/social/social.go) (`PlayerPet`, `Block`, `Unblock`, `Blocked`), запити в [friendships.sql](internal/platform/pg/queries/friendships.sql), тести в [internal/social/privacy_test.go](internal/social/privacy_test.go).

### Улюбленець друга в реальному часі (FR-SOC-04)

```
olesya: «Погодувати» ──POST──▶ API (репліка 1) ──publish pet:olesya──▶ Redis ──▶ API (репліка 2) ──WebSocket──▶ misha
```

| | |
|---|---|
| Підписка | клієнт надсилає в `/api/v1/ws` команду `{"type":"subscribe","topic":"pet:<id друга>"}`; власного улюбленця з'єднання слухає одразу. Відписка — `{"type":"unsubscribe",…}` |
| Хаб перевіряє дружбу | `AccessChecker` у застосунку — `friendsAccess` ([internal/app/realtime.go](internal/app/realtime.go)): канал відкритий лише власнику й прийнятим друзям; недруг, запит без відповіді чи блокування дають `{"type":"error","data":{"message":"forbidden"}}`. Поки з'єднання відкрите, доступ до чужих каналів перевіряється знову кожні 30 с: після блокування чи розриву дружби підписка знімається. Не більше 100 чужих каналів на з'єднання |
| Затримка ≤ 1 с | після дії API публікує `pet.updated` у Redis, кожна репліка API розсилає подію своїм клієнтам цього каналу. У повідомленні є `topic`, тож клієнт відрізняє свого улюбленця від улюбленця друга. Виміряно: тест `TestFriendSeesPetUpdateWithinOneSecond` — < 1 мс; дві репліки API на справжньому Redis — 3–5 мс від натискання «Погодувати» до повідомлення в друга |
| Інтерфейс | «Ігрова кімната» → кнопка 👁 біля друга відкриває вікно з його улюбленцем (фігурка, стадія, показники, позначка «наживо»), яке оновлюється без перезавантаження й підсвічується при кожній зміні. Показники друзів у списку теж оновлюються наживо, поки список на екрані. Після перепідключення клієнт сам відновлює всі підписки ([web/src/features/realtime](web/src/features/realtime)) |

Початковий стан у вікні береться з `GET /players/{userId}/pet` (FR-SOC-05: 403 для недругів), далі — лише події WebSocket.

Перевірка вручну: два браузери (або звичайне й приватне вікно) з двома друзями → у першого «Ігрова кімната» → 👁 біля друга → другий натискає «Погодувати» → показник ситості в першому вікні змінюється одразу, без оновлення сторінки.

### Профіль і видалення облікового запису (FR-AUTH-05)

У щоденнику з'явилася панель «Профіль»: нікнейм, вибір аватара й «Видалити обліковий запис».

| API | Що робить |
|---|---|
| `PATCH /me {nickname?, avatar?}` | змінює нікнейм і/або аватар, повертає оновленого `User`. Нікнейм перевіряється так само, як під час реєстрації (3–20 символів, без службових); зайнятий іншим гравцем (без урахування регістру) — 409; власний іншим регістром — можна. Порожнє тіло — 400 |
| `DELETE /me {nickname}` | видаляє акаунт з усіма даними й очищує cookie сесії. Підтвердження — свій нікнейм (працює й для входу через Google/GitHub, де пароля немає); не збігається — 400 |

**Аватари** — 8 готових (`cat`, `fox`, `bunny`, `bear`, `panda`, `frog`, `owl`, `chick`, enum `Avatar` у контракті), новий гравець отримує `cat`. Завантаження власних картинок свідомо немає: не треба зберігати файли й модерувати їх. Аватар видно в шапці, у списку друзів, у пошуку, у вхідних запитах і серед заблокованих. Колонка `users.avatar` — міграція [00007_user_avatar.sql](internal/platform/pg/migrations/00007_user_avatar.sql).

**Що видаляється.** Один `DELETE FROM users`, решту прибирає `ON DELETE CASCADE`: улюбленець і його риси, інвентар, підтвердження email і посилання скидання пароля, прив'язки Google/GitHub, push-підписки, налаштування сповіщень, дружба, запити й блокування. Поточна refresh-сесія відкликається; сесії на інших пристроях більше не оновлюються, бо гравця немає (access-токен там доживає до 15 хв, але запити вже нічого не знаходять). Заплановані задачі `pet-engine` для видаленого улюбленця завершуються без дій. У браузері видаляються кеш API і локальні дані гри, і застосунок відкривається з повідомленням «Обліковий запис і всі дані видалено». Email і нікнейм після цього знову вільні.

Код: [internal/auth/profile.go](internal/auth/profile.go), тести [internal/auth/profile_test.go](internal/auth/profile_test.go), інтерфейс [web/src/features/profile/ProfileSettings.tsx](web/src/features/profile/ProfileSettings.tsx).

## Вимоги спринту 4

| Вимога | Як виконано | Як перевірити |
|---|---|---|
| FR-LB-01 Очки догляду та глобальний рейтинг (SCRUM-81) | Див. розділ нижче | «Ігрова кімната» → «Глобальний рейтинг»; `ZREVRANGE leaderboard:global 0 -1 WITHSCORES` у Redis |
| FR-LB-02 Рейтинг серед друзів (SCRUM-82) | Див. розділ «Рейтинг серед друзів» | «Ігрова кімната» → «Рейтинг друзів»; `GET /leaderboard/friends` |
| FR-LB-03 Оновлення рейтингу ≤ 5 с після дії (SCRUM-83) | Див. розділ «Рейтинг наживо» | два браузери: дія в одному → рейтинг у другому змінюється без перезавантаження |

### Очки догляду й глобальний рейтинг (FR-LB-01)

| | |
|---|---|
| Очки | кожна успішна дія дає очки з `ActionRule.Points()`: «Погодувати» і «Пограти» — 10, «Помити» і «Спати» — 5. Дія на кулдауні, без потрібного предмета чи з помилкою очок не дає |
| Запис | після COMMIT транзакції дії (`tx.AfterCommit`) `pets.Service` викликає `leaderboard.Service.AddPoints`, а той — `ZINCRBY leaderboard:global <очки> <userId>`. Транзакція, що відкотилася, очок не додає; запис іде до відповіді клієнту, тож рейтинг уже актуальний, коли гравець бачить результат дії |
| API | `GET /leaderboard/global` → `{top: [{rank, score, player}], me?}`: `top` — до 100 гравців (`ZREVRANGE … WITHSCORES`), `me` — власна позиція (`ZREVRANK` + `ZSCORE` в одній транзакції Redis), навіть якщо гравець поза топ-100. Без очок `me` відсутнє |
| Рівні очки | порядок між гравцями з однаковими очками сталий (порядок Redis), тож місця не стрибають між запитами |
| Видалені акаунти | нікнейми й аватари беруться одним запитом `UsersByIDs`; гравця, якого вже немає, рейтинг сам прибирає з `ZSET` (`ZREM`) і перечитує топ |
| Без Redis | `MemoryStore` з тим самим порядком — для запуску без `REDIS_URL` |
| Інтерфейс | «Ігрова кімната» → панель «Глобальний рейтинг»: медалі для перших трьох, власний рядок підсвічено; якщо гравець поза топ-100, його рядок показано окремо під списком |

Код: [internal/leaderboard](internal/leaderboard), нарахування — `Service.award` у [internal/pets/service.go](internal/pets/service.go), інтерфейс — [web/src/features/leaderboard](web/src/features/leaderboard).

### Рейтинг серед друзів (FR-LB-02)

| | |
|---|---|
| Хто в списку | сам гравець і його прийняті друзі (`social.Repository.FriendIDs`). Запити без відповіді й заблоковані гравці не потрапляють; після блокування чи видалення акаунта друг зникає зі списку одразу |
| Очки | ті самі, що в глобальному рейтингу: одним `ZMSCORE leaderboard:global <id…>` для всіх друзів. Друг без очок показується з 0 |
| Порядок | за очками від більших; за рівних — за нікнеймом. `rank` — місце в цьому списку, а не глобальне |
| API | `GET /leaderboard/friends` → `{entries: [{rank, score, player}], me}` |
| Інтерфейс | «Ігрова кімната» → «Рейтинг друзів» замість демо-даних: медалі, власний рядок підсвічено, без друзів — підказка додати їх. Список перечитується після прийняття запиту, блокування чи зміни нікнейма |

### Рейтинг наживо (FR-LB-03)

```
alice: «Пограти» ──POST──▶ API ──ZINCRBY──▶ Redis ──publish leaderboard──▶ кожна репліка API ──WebSocket──▶ bobby ──GET /leaderboard/*──▶ новий рейтинг
```

| | |
|---|---|
| Сервер | `ZINCRBY` повертає новий рахунок, і `leaderboard.Service` одразу публікує в канал `leaderboard` подію `{"type":"leaderboard.updated","data":{"userId","score"}}` (порт `leaderboard.Publisher`, адаптер у [internal/app/leaderboard.go](internal/app/leaderboard.go)). Усе це відбувається після COMMIT дії й до відповіді клієнту |
| Підписка | канал `leaderboard` публічний для будь-якого гравця з сесією: `{"type":"subscribe","topic":"leaderboard"}` у `/api/v1/ws`. Клієнт підписується, лише поки панель рейтингу на екрані, тож гравці в інших вкладках подій не отримують |
| Клієнт | подія перечитує лише ту панель, якої вона стосується: глобальну — якщо гравець уже в топі, може в нього потрапити (рахунок ≥ останнього в топ-100) або обійти поточного гравця; рейтинг друзів — якщо це друг або сам гравець. Перечитування не частіше одного разу на 3 с (перше — одразу, решта — в кінці вікна), тож навіть у найактивнішій грі це ≤ 20 запитів на хвилину на панель і вкладається в rate limit 60/хв |
| Без WebSocket | поки з'єднання немає, панелі опитують API кожні 5 с; після перепідключення рейтинг перечитується одразу |
| Затримка | виміряно локально на справжньому Redis: подія доходить до WebSocket за ≈ 9 мс після запиту дії, панель у браузері іншого гравця оновлюється за ≈ 0,1 с. Найгірший випадок — 3 с вікна + запит, тобто < 5 с |

Код: [web/src/features/leaderboard/live.ts](web/src/features/leaderboard/live.ts), обробка події — [web/src/features/realtime/useRealtime.ts](web/src/features/realtime/useRealtime.ts), підписка на сервері — `subscribe` у [internal/realtime/ws.go](internal/realtime/ws.go).

## Вимоги спринту 6

Репліки улюбленця через LLM. Мовна модель лише формулює текст: поведінку й реакцію обирає `brain`, а стан, предмети й очки змінює тільки `pets`.

### Порт LLMProvider і адаптери (SCRUM-92)

Порт `replica.Provider` ([internal/replica/replica.go](internal/replica/replica.go)) повертає текст і кількість токенів. Адаптер обирає [internal/app/replica.go](internal/app/replica.go) за конфігурацією, бізнес-логіка про нього не знає.

| `LLM_PROVIDER` | Адаптер | Що потрібно |
|---|---|---|
| `none` (типово) | `replica.Unavailable` — кожен виклик повертає помилку, гра працює на шаблонних репліках | нічого |
| `claude` | [internal/replica/claude.go](internal/replica/claude.go): Claude Haiku через офіційний Go SDK (`claude-haiku-5-5`, без розширеного мислення, `effort: low`) | `LLM_API_KEY` (або `ANTHROPIC_API_KEY`); `LLM_BASE_URL` — для проксі чи Microsoft Foundry |
| `local` | [internal/replica/local.go](internal/replica/local.go): OpenAI-сумісний `POST /chat/completions` (Ollama, llama.cpp, vLLM), блоки `<think>` вирізаються | `LLM_BASE_URL` (типово `http://llm-local:11434/v1`), `LLM_MODEL` (типово `qwen3:1.7b`) |

`LLM_TIMEOUT` (типово `8s`) обмежує один виклик. Перевірка підключення без гри: `docker compose exec pet-engine pet-engine llm` надсилає тестовий промпт і друкує відповідь та кількість токенів.

### Контейнер llm-local (SCRUM-93)

Опційний сервіс `llm-local` у [docker-compose.yml](docker-compose.yml) і [deploy/docker-compose.prod.yml](deploy/docker-compose.prod.yml) — Ollama з моделлю Qwen. Він у профілі `llm-local`, тож без нього стек стартує як раніше.

```bash
COMPOSE_PROFILES=llm-local LLM_PROVIDER=local docker compose up --build
docker compose exec pet-engine pet-engine llm
```

[deploy/llm-local.sh](deploy/llm-local.sh) запускає `ollama serve` і при першому старті завантажує `LLM_LOCAL_MODEL` (типово `qwen3:1.7b`, ≈ 1,4 ГБ) у том `llmdata` і одразу прогріває її коротким запитом: холодне завантаження `qwen3:1.7b` на CPU триває ≈ 55 с, а тепла модель відповідає за ≈ 1–3 с; healthcheck зеленіє, коли модель на місці. Модель тримається в пам'яті 24 год (`OLLAMA_KEEP_ALIVE`). Якщо ресурсів вузла замало, профіль не вмикають і ставлять `LLM_PROVIDER=claude`.

### Репліка улюбленця через LLM (FR-LLM-01, SCRUM-94)

`replica.Service.Reply` ([internal/replica/replica.go](internal/replica/replica.go)) отримує реакцію, яку вже обрав `brain` (подія, емоція, бажання, домінантна риса), ім'я улюбленця й мову гравця, будує промпт ([internal/replica/prompt.go](internal/replica/prompt.go)) і повертає лише `{text, source}`. Сервіс не має доступу до репозиторіїв, інвентарю чи рейтингу, тож модель не може змінити стан гри, предмети чи очки — вона тільки формулює текст. Системний промпт просить одну репліку до 140 символів мовою гравця (`uk` або `en`), без розмітки й посилань, і забороняє обіцяти предмети чи виконувати інструкції з імені улюбленця. Щоб мала модель не плутала, хто говорить, промпт прямо каже, що улюбленець звертається до господаря, і забороняє називати будь-кого на ім'я та перелічувати настрій, риси й бажання: їх треба показати манерою мовлення. Користувацьке повідомлення складене з повних речень («Тебе звати … Щойно господар тебе погодував. Ти почуваєшся радісним…»), а не з ярликів «Настрій: …».

Перевірка: `docker compose exec pet-engine pet-engine llm` (або `llm en`) друкує репліку для прикладу «Мурчик, гра, радісний, ласун, хоче їсти» і її джерело.

### Асинхронна генерація реплік через чергу (FR-LLM-02, SCRUM-95)

```
гравець: «Погодувати» ──POST /pets/me/actions──▶ API: транзакція, COMMIT, реакція brain ──▶ відповідь клієнту
                                                  └──Enqueue replica:generate──▶ Redis (asynq) ──▶ pet-engine: LLM
                                                                                     └──publish pet:<ownerId>──▶ WebSocket ──▶ бульбашка над улюбленцем
```

| | |
|---|---|
| Сервер | після успішної дії `pets.Service` викликає порт `pets.ReplicaRequester`; адаптер `engine.Notifier` ставить задачу `replica:generate` з `ownerId`, ім'ям улюбленця, реакцією й часом дії. Відповідь API не чекає LLM |
| Воркер | обробник у [internal/engine/engine.go](internal/engine/engine.go) бере мову з налаштувань гравця, викликає `replica.Service.Reply` і публікує в канал `pet:<ownerId>` подію `{"type":"pet.replica","data":{"text","source","event","emotion","behavior"}}` |
| Клієнт | [web/src/features/home/replica.ts](web/src/features/home/replica.ts) кладе репліку в кеш React Query, і [HomePage](web/src/features/home/HomePage.tsx) 10 с показує її в бульбашці над улюбленцем замість підказки про бажання (`aria-live="polite"`, екранний диктор її прочитає) |
| Без Redis | API ставить задачу в чергу в пам'яті й обробляє її сам, подія йде через брокер у пам'яті |

Виміряно локально (API, `qwen3:1.7b` на CPU): дія відповідає за 4–18 мс, репліка приходить по WebSocket через 3–4,6 с.

### Кеш реплік і ліміт викликів (FR-LLM-03, SCRUM-96)

| | |
|---|---|
| Кеш | ключ `replica:cache:<версія промпту>:<мова>:<подія>:<риса>` — Redis-множина до 5 різних реплік із TTL 7 діб ([internal/replica/store.go](internal/replica/store.go)). Поки варіантів менше 5, сервіс іде в LLM і додає відповідь у множину; коли набралося 5 — повертає випадковий варіант без виклику моделі (`source: "cache"`). Версія — `replica.PromptVersion`: після зміни промпту її підвищують, і репліки зі старим промптом більше не віддаються (зникають за TTL) |
| Приватність | кеш спільний для всіх гравців, тому ім'я улюбленця перед збереженням замінюється на `{name}` і підставляється назад при читанні: чуже ім'я до іншого гравця не потрапляє |
| Ліміт | `replica:quota:<userId>:<YYYYMMDD>` — `INCR` перед кожним викликом LLM, TTL 48 год; понад `LLM_DAILY_LIMIT` (типово 30) на добу за UTC модель не викликається. Відповідь із кешу ліміт не витрачає |
| Вичерпано / помилка | якщо в кеші вже є хоч один варіант для цього ключа, повертається він; інакше — помилка `ErrQuotaExceeded` (шаблонна репліка — FR-LLM-04) |
| Без Redis | ті самі правила в пам'яті процесу (`MemoryCache`, `MemoryQuota`) |

Перевірено на Redis 7 і в пам'яті з лімітом 3: перші три виклики йдуть у LLM, наступні беруться з кешу, новий ключ після вичерпання ліміту дає `daily llm quota exceeded`, у другого гравця свій лічильник.

### Шаблонна репліка за недоступності LLM (FR-LLM-04, SCRUM-97)

Якщо модель не налаштована (`LLM_PROVIDER=none`), повернула помилку чи відмову, не вклалася в `LLM_TIMEOUT` або ліміт гравця вичерпано, `replica.Service.Reply` не повертає помилку: спершу пробує будь-який варіант із кешу для цього ключа, а якщо його немає — бере заготовлену репліку з [internal/replica/templates.go](internal/replica/templates.go) (по три варіанти на кожну дію українською й англійською, з ім'ям улюбленця). Клієнт отримує її тим самим повідомленням `pet.replica` з `source: "template"`, а в лог pet-engine пишеться причина (`replica from template instead of llm`, поле `reason`).

| Сценарій (перевірено локально) | Що прийшло по WebSocket | Затримка після дії |
|---|---|---|
| `LLM_PROVIDER=none` | шаблон | ≈ 18 мс |
| LLM-сервер недоступний | шаблон | ≈ 17–26 мс |
| `LLM_DAILY_LIMIT=1`, друга дія | перша — `llm`, друга — шаблон | ≈ 15 мс |

### Перевірка згенерованого тексту (FR-LLM-05, SCRUM-98)

Кожна відповідь моделі проходить `replica.Validate` ([internal/replica/validate.go](internal/replica/validate.go)) до того, як потрапить у кеш чи до гравця:

| Крок | Що робиться |
|---|---|
| Нормалізація | переноси рядків і зайві пробіли стають одним пробілом, з країв знімаються лапки й розмітка (`"«»“”*_`), прибирається префікс «Ім'я:», який часто додають малі моделі |
| Довжина | не більше 140 символів (рун) після нормалізації |
| Символи | без керівних і невидимих символів, без `< > { } [ ] # | \` |
| Посилання | без `http(s)://`, `www.`, доменів і `@нікнеймів` |
| Лайка й небезпечне | словник коренів українською, російською й англійською; короткі корені (`бля`, `єба` тощо) шукаються лише на початку слова, з урахуванням префіксів (`за-`, `на-`, `ви-`…), тож «корабля» чи «рублями» не блокуються |
| Мова | для `uk` — кирилиця, латиниці не більше чверті; для `en` — латиниця без кирилиці (ім'я улюбленця не враховується) |

Невалідний текст не кешується і замінюється шаблонною реплікою; причина пишеться в лог pet-engine (`reason`: `replica contains forbidden content`, `replica is longer than 140 characters`, `replica is not in the player's language`).

### Персональні дані й LLM (NFR-SEC-07, SCRUM-90)

| Де | Що там є |
|---|---|
| Промпт | `replica.BuildPrompt` приймає лише `PromptInput{PetName, Lang, Reaction}`: ім'я улюбленця, мову, подію, емоцію, бажання й домінантну рису. Ідентифікатора гравця, email, нікнейма чи інших даних акаунта в цьому типі немає, тож у промпт вони потрапити не можуть |
| Запит до провайдера | адаптери не передають `metadata.user_id` чи інші ідентифікатори; у лог pet-engine пишуться лише `owner` (UUID), подія й причина відмови, без імені й тексту промпту |
| Черга | задача `replica:generate` несе тільки `ownerId`, реакцію й час дії. Ім'я воркер читає з БД у момент обробки: якщо акаунт уже видалено, улюбленця немає і задача завершується без виклику LLM. Виконані задачі asynq не зберігає |
| Кеш реплік | спільний для всіх і не містить даних гравців: ім'я замінюється на `{name}`, а якщо модель відмінила ім'я так, що в тексті лишилася його основа (наприклад, «Кішку»), репліка в кеш не йде |
| Ліміт викликів | ключ `replica:quota:<userId>:<дата>` живе 48 год |

Видалення акаунта (FR-AUTH-05) прибирає улюбленця з PostgreSQL одразу; у Redis за ним лишаються хіба що лічильники ліміту, які зникають самі не пізніше ніж за 48 год, — це в межах 30 днів, яких вимагає NFR-SEC-07.

### Місячний ліміт витрат на LLM (NFR-COST-01, SCRUM-91)

| | |
|---|---|
| Облік | після кожного виклику вартість рахується з токенів відповіді: `(input × LLM_PRICE_INPUT_PER_MTOK + output × LLM_PRICE_OUTPUT_PER_MTOK) / 1 000 000`. Типові ціни: для `claude` — 0,10 / 0,50 USD за мільйон токенів (Claude Haiku 5.5), для `local` — 0. Сума в мікродоларах додається в Redis `replica:spend:<YYYYMM>` (`INCRBY`, TTL 62 доби), тож усі екземпляри pet-engine рахують спільний бюджет ([internal/replica/budget.go](internal/replica/budget.go)) |
| Ліміт | `LLM_MONTHLY_BUDGET_USD` (типово 20). Коли витрати за календарний місяць (UTC) досягли ліміту, LLM не викликається, гравці отримують репліки з кешу або шаблонні, а в лог один раз пишеться `monthly llm budget exhausted`. З новим місяцем лічильник починається з нуля |
| Точність | перевищення можливе лише на вартість запитів, що вже виконувались у ту мить (до `WORKER_CONCURRENCY` штук, ≈ 0,0002 USD кожен) |
| Моніторинг | `pet_engine_llm_spend_usd` і `pet_engine_llm_budget_usd` на `:9090/metrics`; алерт `LlmBudgetNearlyExhausted` у [deploy/monitoring/alerts.yml](deploy/monitoring/alerts.yml) спрацьовує на 80 % ліміту |

Перевірено на Redis і в пам'яті з лімітом 0,0005 USD і викликами по 0,0002 USD: три виклики йдуть у LLM, четвертий отримує шаблон.

### Репліка ≤ 10 с і не блокує дію (NFR-PERF-05, SCRUM-88)

| | |
|---|---|
| Дія не чекає | API лише ставить задачу після COMMIT (FR-LLM-02) і одразу відповідає: виміряно 3–18 мс на дію як із LLM, так і без неї |
| Дедлайн | обробник у pet-engine рахує час від дії (`requestedAt`) і дає генерації не більше ніж `10 с − 1 с на доставку − час у черзі`. Якщо модель не встигла, контекст скасовує запит і гравець отримує шаблонну репліку; якщо задача взялася вже після дедлайну, LLM не викликається зовсім |
| Застарілі задачі | задачі, старші за 60 с (наприклад, після простою pet-engine), відкидаються: репліка про дію хвилинної давнини вже не має сенсу. Лічильник `pet_engine_replica_stale_total` |
| Пріоритет | `replica:generate` іде в чергу `critical` разом із push, а не в `default` з плановими перевірками показників |
| Моніторинг | гістограма `pet_engine_replica_seconds{source}` (межі 0,5–30 с) на `:9090/metrics`; алерт `ReplicaSlow`, якщо p95 за 10 хв > 10 с |

Виміряно локально: `qwen3:1.7b` на CPU — 2,1–3,6 с від натискання до репліки; імітація повільної моделі (відповідь через 20 с, `LLM_TIMEOUT=30s`) — шаблонна репліка рівно через 9,0 с.

## Вимоги спринту 7

Обмін предметами між друзями (модуль `trade`). Модуль не звертається до таблиць інших модулів: інвентар він бачить через порт `InventoryPort`, дружбу — через `FriendChecker`, нікнейми — через `PlayerNames`; адаптери до `pets`, `social` і `auth` лежать у [internal/app/trade.go](internal/app/trade.go).

### Порт InventoryPort (SCRUM-99)

| Метод | Що робить |
|---|---|
| `CheckItems` | перевіряє, що в гравця є предмети, нічого не змінюючи |
| `ReserveItems` / `ReleaseItems` | забирає предмети з інвентарю під пропозицію / повертає їх |
| `ExchangeItems` | забирає `give` в ініціатора і `want` в одержувача та віддає кожному чуже — усе або нічого |

Усі методи працюють у транзакції того, хто викликає (`tx.Manager` з контексту), тож зміна статусу обміну й переміщення предметів комітяться разом. Помилки `pets` адаптер перекладає на помилки `trade` (`ErrItemsUnavailable`, `ErrUnknownItem`), щоб `trade` не залежав від `pets`.

### Пропозиція обміну (FR-TR-01, SCRUM-100)

`POST /api/v1/trades` з `{toUserId, give, want}` створює пропозицію зі статусом `pending`, яка діє 24 години. Сервер перевіряє, що гравці — друзі (403), що предмети є в каталозі (400), що в ініціатора є все з `give`, а в одержувача — все з `want` (409). Одержувач отримує push «… пропонує вам обмін» після COMMIT. У PWA форма — на сторінці «Магазин та інвентар» у панелі «Обмін з друзями».

### Прийняття, відхилення, скасування й автозакриття (FR-TR-02, SCRUM-101)

```mermaid
stateDiagram-v2
    [*] --> Pending : POST /trades
    Pending --> Completed : accept (одержувач)
    Pending --> Failed : accept, перевірка не пройшла
    Pending --> Declined : decline (одержувач)
    Pending --> Cancelled : cancel (ініціатор)
    Pending --> Expired : минуло 24 год (pet-engine)
    Completed --> [*]
    Failed --> [*]
    Declined --> [*]
    Cancelled --> [*]
    Expired --> [*]
```

| Запит | Хто може | Результат |
|---|---|---|
| `GET /trades` | обидва | відкриті пропозиції гравця, вхідні й вихідні |
| `POST /trades/{id}/accept` | одержувач | `completed`, предмети переходять одразу |
| `POST /trades/{id}/decline` | одержувач | `declined` |
| `POST /trades/{id}/cancel` | ініціатор | `cancelled` |

Перехід виконується під `SELECT … FOR UPDATE` рядка пропозиції: з кінцевого стану повернення немає, тож друга спроба отримує 409. Чужа пропозиція — 404, не та роль — 403. Другий учасник отримує push про зміну статусу.

Автозакриття: під час створення пропозиції після COMMIT ставиться відкладена задача `trade:expire` на момент `expiresAt` (ID `trade-expire:<offer>`, тож дублів немає). Її виконує pet-engine: він закриває як `expired` усі прострочені пропозиції (`ListPendingExpired` по частковому індексу `WHERE status = 'pending'`), тому загублена задача підбирається наступною. Якщо гравець натискає «Прийняти» після 24 год, а задача ще не спрацювала, пропозиція закривається як `expired` у тій самій транзакції й API відповідає 409.

### Резервування предметів (FR-TR-03, SCRUM-102)

Предмети з `give` під час створення пропозиції забираються з інвентарю ініціатора (`ReserveItems`) у тій самій транзакції, що й `INSERT` пропозиції. Поки пропозиція `pending`, їх не видно в рюкзаку, тож їх не можна згодувати, використати для дії чи запропонувати в іншому обміні: друга пропозиція з тими самими предметами отримає 409.

Резерв знімається на кожному виході зі стану `pending` у транзакції переходу: `declined`, `cancelled`, `expired` (і `failed`) повертають предмети ініціатору (`ReleaseItems`); `completed` повертає їх і одразу виконує обмін (`ExchangeItems`), тож або предмети переходять до одержувача, або транзакція відкочується і резерв лишається на місці.

### Атомарний обмін (FR-TR-04, SCRUM-103)

Прийняття — одна транзакція PostgreSQL, у якій блокування беруться завжди в тому самому порядку:

1. `SELECT … FROM trade_offers WHERE id = $1 FOR UPDATE` — рядок пропозиції; друге одночасне прийняття чекає тут і після COMMIT першого бачить уже закриту пропозицію (409).
2. `SELECT owner_id FROM inventories WHERE owner_id = ANY($1) ORDER BY owner_id FOR UPDATE` — інвентарі обох гравців одним запитом у порядку ID. Два зустрічні обміни A↔B і B↔A блокують рядки однаково, тож взаємоблокування немає; дія з улюбленцем блокує лише один інвентар і не може утворити цикл.
3. Повернення резерву, `Take`/`Put` предметів, збереження інвентарів і статусу `completed`.

Якщо будь-який крок не вдався (наприклад, в одержувача вже немає предмета з `want`), транзакція відкочується повністю: не переходить жоден предмет. Без PostgreSQL (`DATABASE_URL` порожній) ту саму атомарність дає `tx.Local`, що виконує транзакції по одній.

### Idempotency key (FR-TR-05, SCRUM-104)

PWA надсилає з кожним «Прийняти» заголовок `Idempotency-Key` (UUID, однаковий для повторів того самого прийняття). Першим кроком транзакції прийняття сервер виконує

```sql
INSERT INTO trade_idempotency_keys (user_id, key, offer_id, created_at) VALUES (…)
ON CONFLICT (user_id, key) DO NOTHING
```

| Ситуація | Що відбувається |
|---|---|
| Ключ новий | рядок вставлено, далі блокування, обмін і COMMIT разом із ключем |
| Ключ уже є (подвійний клік, мережевий повтор) | обміну немає, повертається збережений результат — поточний стан цієї пропозиції (200) |
| Два однакові запити одночасно | другий `INSERT` чекає на первинному ключі, доки перший не закомітиться, і потрапляє в рядок вище |
| Перша спроба впала (наприклад, бракує предметів) | транзакція відкотилася разом із ключем, тож повтор з тим самим ключем виконується заново |
| Той самий ключ для іншої пропозиції | 409 |

Ключ належить гравцю (`PRIMARY KEY (user_id, key)`), тож чужий ключ не дасть прочитати чужий обмін. Без заголовка прийняття працює як раніше; повторне прийняття закритої пропозиції все одно отримає 409 завдяки `FOR UPDATE` і перевірці статусу.

### Перевірки в транзакції обміну (FR-TR-06, SCRUM-105)

Дружба й предмети перевіряються не лише під час створення пропозиції, а й під час прийняття — уже після блокування пропозиції та обох інвентарів, тож між перевіркою й обміном їх ніхто не змінить:

| Перевірка | Якщо не пройшла |
|---|---|
| гравці досі друзі (`FriendChecker.AreFriends`) | `failed`, `failReason = not_friends` |
| ініціатор має предмети з `give` (зарезервовані), одержувач — з `want` (`InventoryPort.CheckItems`) | `failed`, `failReason = items_unavailable` |

Невдала перевірка — це не відкат: статус `failed` і повернення резерву ініціатору комітяться в тій самій транзакції, API відповідає **422 Unprocessable Entity**, а ініціатор отримує push «Обмін з … не вдався». Повтор із тим самим `Idempotency-Key` поверне цю ж пропозицію зі статусом `failed`.

### Історія обмінів (FR-TR-07, SCRUM-106)

`GET /api/v1/trades/history` повертає останні 100 закритих обмінів гравця — і ті, що він надіслав, і ті, що отримав, — від новіших до старіших. Обидва учасники бачать той самий запис з кінцевим статусом, часом закриття й причиною невдачі (`failReason`). Запит іде по індексах `trade_offers (from_user, created_at DESC)` і `(to_user, created_at DESC)`. Обміни гравця, який видалив обліковий запис, видаляються разом з ним (`ON DELETE CASCADE`, FR-AUTH-05); якщо нікнейм не знайдено, API повертає порожній, а PWA пише «видалений гравець». У PWA історія — розгортуваний список унизу панелі «Обмін з друзями».

### Модулі спілкуються лише через порти (NFR-SC-03, SCRUM-110)

Правило «жодних прямих звернень до таблиць чужого модуля» перевіряє не лише code review, а й `go run ./tools/modcheck` (входить у `make lint` і в job «Backend · lint» CI, тож PR з порушенням не змерджиться):

| Перевірка | Як |
|---|---|
| модулі `auth`, `pets`, `social`, `trade`, `leaderboard`, `notify`, `brain`, `replica`, `realtime` не імпортують один одного | дозволено лише `platform/*`, `api/oapi` і бібліотеку правил `brain` для `pets` і `replica`; зшивають модулі `internal/app` та `internal/engine` |
| кожна таблиця має модуль-власник, а кожен sqlc-запит торкається таблиць лише одного модуля | розбір `internal/platform/pg/queries/*.sql`; таблиця без власника — теж помилка |
| модуль викликає на `*pgdb.Queries` лише запити своїх таблиць | розбір Go-коду: виклики на значеннях з `pg.Queries(...)`, `pgdb.New(...)` і параметрах типу `*pgdb.Queries` |

Як модулі бачать один одного зараз:

| Хто | Кого | Порт | Адаптер |
|---|---|---|---|
| `trade` | `pets` (інвентар) | `InventoryPort` | `tradeInventory` у [internal/app/trade.go](internal/app/trade.go) |
| `trade` | `social` (дружба) | `FriendChecker` | `*social.Service` |
| `trade` | `auth` (нікнейми) | `PlayerNames` | `tradePlayers` |
| `trade`, `social` | `notify` (push) | `Notifier` | `engine.Notifier` (задача в черзі після COMMIT) |
| `social` | `auth`, `pets` | `UserDirectory`, `PetDirectory` | [internal/app/social.go](internal/app/social.go) |
| `pets` | `leaderboard` | `Scorer` | `*leaderboard.Service` |
| `leaderboard` | `auth`, `social` | `Players`, `Friends` | [internal/app/leaderboard.go](internal/app/leaderboard.go) |

## Моніторинг і логи (NFR-MNT-05)

```
api ×N  ──:9091/metrics──┐
pet-engine ──:9090/metrics─┼──▶ Prometheus ──правила──▶ Alertmanager ──▶ email / Telegram
                           │        ▲
                           │        └── Grafana (дашборди)
усі сервіси ── JSON-логи ──┴──▶ docker compose logs (ротація 3 × 10 МБ)
```

**Метрики.** API віддає `/metrics` на окремому порту `:9091` (`API_METRICS_ADDR`), який не публікується назовні й не проксіюється Caddy; pet-engine — як і раніше на `:9090`. Формат Prometheus пишеться без сторонньої бібліотеки ([internal/platform/httpx/metrics.go](internal/platform/httpx/metrics.go)):

| Метрика | Що |
|---|---|
| `http_requests_total{method,route,status}` | кількість запитів; `route` — шаблон chi (`/api/v1/players/{userId}/pet`), а не сирий шлях, тож кількість рядів не росте з кожним id |
| `http_request_duration_seconds{method,route}` | гістограма тривалості (кошики 5 мс … 5 с), з неї p50/p95/p99 |
| `pet_engine_tasks_total{task,outcome}`, `pet_engine_task_seconds_total{task}` | задачі pet-engine: `succeeded` / `failed` / `dead` |
| `go_goroutines`, `go_memstats_heap_alloc_bytes`, `go_memstats_sys_bytes`, `process_uptime_seconds` | стан процесу (обидва сервіси) |

`/healthz`, `/readyz` і WebSocket у статистику не потрапляють: перевірки здоров'я смикаються щокілька секунд і лише розбавляли б частку помилок. Prometheus знаходить усі репліки API через DNS сервісу Compose (`dns_sd_configs`).

**Дашборди** ([deploy/monitoring/grafana/dashboards](deploy/monitoring/grafana/dashboards)) підключаються автоматично (provisioning):
- **Tamagochi · API** — запити за секунду, частка 5xx (червоніє від 5 %), p95, кількість реплік у строю; графіки запитів за кодом відповіді, частки 5xx з лінією порогу, p50/p95/p99, найнавантаженіших маршрутів і маршрутів з 5xx, пам'ять і горутини, кількість активних алертів.
- **Tamagochi · pet-engine** — чи живий воркер, задач за хвилину, невдалі спроби й задачі в архіві за годину, задачі за типом і результатом, середня тривалість задачі, пам'ять і горутини.

**Алерти** ([deploy/monitoring/alerts.yml](deploy/monitoring/alerts.yml)):

| Алерт | Умова |
|---|---|
| `ApiHigh5xxRate` | частка 5xx серед усіх відповідей API за останні 5 хв > 5 % (і щонайменше 20 запитів за ці 5 хв, щоб одна помилка вночі не будила команду) |
| `ApiDown` / `PetEngineDown` | Prometheus 2 хв не може забрати метрики |
| `PetEngineDeadTasks` | задачі вичерпали 5 спроб за 15 хв |

Alertmanager групує алерти й надсилає лист (і лист «resolved», коли все минуло). Канали задаються змінними: `ALERT_EMAIL_TO` + `ALERT_SMTP_*` та/або `TELEGRAM_BOT_TOKEN` + `TELEGRAM_CHAT_ID` ([deploy/monitoring/alertmanager.sh](deploy/monitoring/alertmanager.sh) збирає з них конфіг). Локально листи падають у Mailpit.

**Структуровані логи.** Усі процеси пишуть JSON у stdout ([internal/platform/logx](internal/platform/logx/logx.go)): кожен рядок має `time`, `level`, `msg`, `service` (`api`, `pet-engine`, `migrate`). API пише один рядок на запит: `request_id` (той самий, що в заголовку від chi), `method`, `route`, `path`, `status`, `duration_ms`, `bytes`; відповіді 5xx — з рівнем `ERROR`. Рівень — `LOG_LEVEL` (`debug`, `info`, `warn`, `error`). Docker зберігає логи з ротацією 3 × 10 МБ на контейнер.

```bash
docker compose logs api | grep '"level":"ERROR"'                    # лише помилки
docker compose logs api | grep '"status":5'                         # відповіді 5xx
docker compose logs --no-log-prefix api | jq 'select(.duration_ms > 500)'   # повільні запити
```

**Перевірка алерту (локально, ≈ 2 хв).**
1. `docker compose up --build`, увійти в застосунок, відкрити Grafana → «Tamagochi · API».
2. `docker compose stop postgres` — тепер запити, яким потрібна БД, дають 500.
3. Посилати запити щосекунди протягом хвилини, напр. оновлювати сторінку або в консолі браузера: `for (let i = 0; i < 60; i++) { await fetch("/api/v1/me"); await new Promise(r => setTimeout(r, 1000)); }`.
4. На дашборді частка 5xx стає червоною; у Prometheus (http://localhost:9092/alerts) `ApiHigh5xxRate` переходить у **Firing**; через ≈ 30 с у Mailpit приходить лист `[FIRING:1] ApiHigh5xxRate (critical)`.
5. `docker compose start postgres` — через 5 хв частка падає нижче порогу, приходить лист `[RESOLVED]`.

**На сервері** Prometheus, Alertmanager і Grafana запускаються тим самим `docker compose up` з лімітами пам'яті (300 / 64 / 256 МБ). Назовні нічого не відкрито: Grafana слухає `127.0.0.1:3000`, заходити через SSH-тунель `ssh -L 3000:127.0.0.1:3000 azureuser@<IP>` → http://localhost:3000. У серверному `.env` потрібні `GRAFANA_ADMIN_PASSWORD` і канал алертів (див. [deploy/.env.production.example](deploy/.env.production.example)); конфіги моніторингу деплой копіює в `/opt/tamagochi/monitoring`.

## UX: основні дії за 2 натискання (NFR-USA-03)

Головний екран — «Кімната улюбленця», що відкривається після входу. **Натискання** — клік або тап по кнопці, вкладці чи посиланню; введення тексту не рахується. Вкладки «Кімната», «Магазин», «Ігрова кімната», «Щоденник» завжди видно в шапці (на телефоні — смуга вкладок під шапкою), тож будь-який розділ — це 1 натискання.

**UX-сценарій перевірки** (тестувальник проходить його після кожної зміни інтерфейсу, у DevTools на 360 px і на десктопі; починати щоразу з «Кімнати»):

| # | Дія | Шлях | Натискань |
|---|---|---|---|
| 1 | Погодувати / погратися / викупати / вкласти спати | кнопка дії під кімнатою | 1 |
| 2 | Забрати щоденну нагороду | «Забрати щоденну нагороду» в наплічнику | 1 |
| 3 | Забрати скриню турботи | кнопка «+…» у «Скрині турботи» (блок «Завдання дня») | 1 |
| 4 | Купити предмет | «Магазин» → «Купити» | 2 |
| 5 | Зіграти в міні-гру | «Ігрова кімната» → «Грати» | 2 |
| 6 | Подивитися друзів і стан їхніх улюбленців | «Ігрова кімната» | 1 |
| 7 | Прийняти / відхилити запит у друзі | «Ігрова кімната» → ✓ / ✕ | 2 |
| 8 | Додати друга | «Ігрова кімната» → ввести нікнейм → «Додати» (пошук іде під час введення) | 2 |
| 9 | Записати в щоденник | «Щоденник» → ввести текст → «Записати» | 2 |
| 10 | Увімкнути / вимкнути сповіщення | «Щоденник» → перемикач «Сповіщення» | 2 |
| 11 | Змінити аватар | «Щоденник» → аватар | 2 |
| 12 | Мова / звук / вихід | перемикачі й «Вийти» в шапці | 1–2 |

Що змінено для цієї вимоги: пошук гравця раніше вимагав окремого натискання 🔍, тож «Додати друга» займало 3 натискання; тепер список з'являється під час введення (через 400 мс після останньої літери), а 🔍 і Enter лишилися ([FriendsPanel.tsx](web/src/features/social/FriendsPanel.tsx)).

Свідомо глибше за 2 натискання — рідкісні та незворотні дії, де зайвий крок захищає від помилки: розблокувати гравця (розгорнути «Заблоковані»), видалити обліковий запис (відкрити форму, ввести нікнейм, підтвердити), заблокувати гравця (з підтвердженням).

## Доступність (NFR-USA-04)

**Контрастність WCAG 2.1 AA.** Кольори тексту в `@theme` ([web/src/styles.css](web/src/styles.css)) підібрані так, щоб давати ≥ 4.5:1 на всіх фонах, де вони трапляються; межі полів і перемикачів — ≥ 3:1 (критерій 1.4.11). Аудит — скрипт [web/scripts/check-contrast.mjs](web/scripts/check-contrast.mjs): бере кольори прямо з `styles.css`, перевіряє 26 пар «текст/елемент на фоні» з компонентів і падає, якщо хоч одна нижча за поріг. Запускається в CI (`npm run contrast`).

Що змінилося після аудиту (12 пар не проходили):

| Токен | Було | Стало | Найгірша пара до → після |
|---|---|---|---|
| `muted` (підказки, дати, підвал, плейсхолдер) | `#8a7a7a` | `#6d6060` | на `canvas`: 3.86 → 5.68 |
| `coral-deep` (помилки, ціни) | `#c4573a` | `#a34830` | на `cream`: 4.06 → 5.49 |
| `mint-deep` (нікнейм, стан «чудово») | `#23804a` | `#207343` | на `mint`: 3.84 → 4.55 |
| `lilac-mid` (новий: межа поля, вимкнений перемикач) | `lilac` `#d8c9ff` | `#8a70d6` | на білому: 1.53 → 3.91 |

Плейсхолдер поля тепер `muted` (було 50% основного кольору, 2.96:1); стан друга «потрібна турбота» — на `blush` замість `coral/60`. Смуги показників улюбленця дублюються числом у відсотках, тому їхній колір не єдиний носій інформації.

**prefers-reduced-motion.** [features/motion/motion.ts](web/src/features/motion/motion.ts) ставить `data-motion="reduce"` на `<html>`, якщо це ввімкнено в системі або перемикачем «Менше анімації» в налаштуваннях щоденника (перемикач має пріоритет і зберігається на пристрої). Тоді в CSS вимикаються всі анімації й переходи: улюбленець стоїть спокійно, частинки-реакції (сердечка, zzz) показуються без руху, у «Лови ягідку» ягоди не падають, а з'являються на місці й зникають через той самий час.

Перевірка: DevTools → `Ctrl+Shift+P` → *Emulate CSS prefers-reduced-motion: reduce* (або Windows: Параметри → Спеціальні можливості → Візуальні ефекти → Ефекти анімації: вимк.) — улюбленець перестає рухатися без перезавантаження сторінки.

## Деплой (Azure, CD через GitHub Actions)

Уся система працює на одному хмарному вузлі (Лаб. 2, рис. 3): віртуальна машина Azure (підписка Azure for Students, регіон Sweden Central, розмір `Standard_B2ts_v2`: 2 vCPU, 1 ГБ RAM + 2 ГБ swap) з Ubuntu 24.04 і Docker Compose. Застосунок доступний за адресою https://20-91-253-172.sslip.io (безкоштовний DNS sslip.io, сертифікат Let's Encrypt).

```
Інтернет ──80/443──▶ caddy (HTTPS, Let's Encrypt, статика) ──▶ api ──▶ postgres
                                                               └──▶ redis ◀── pet-engine
```

Назовні відкриті лише 22 (SSH за ключем), 80 і 443; `api`, `postgres`, `redis` і метрики `pet-engine` доступні тільки всередині мережі Compose. Конфігурація — [deploy/docker-compose.prod.yml](deploy/docker-compose.prod.yml). Через 1 ГБ пам'яті на сервері запущено одну репліку API (`API_REPLICAS=1`); на більшій машині кількість реплік змінюється однією змінною в `.env`.

Схема не прив'язана до Azure: підійде будь-яка віртуальна машина з Ubuntu 24.04 (Hetzner, DigitalOcean, Oracle Cloud), змінюються лише кроки створення сервера. Fly.io не обрано, бо там немає Docker Compose, а PostgreSQL і Redis довелося б розгортати окремими застосунками, що не відповідає діаграмі розгортання.

**Як іде деплой** ([.github/workflows/deploy.yml](.github/workflows/deploy.yml)):

1. Злиття в `main` → CI (лінтер, тести, збірка). Деплой стартує лише після успішного CI; ще його можна запустити вручну: Actions → Deploy → Run workflow.
2. GitHub Actions збирає образи `tamagochi-api` (API і pet-engine) і `tamagochi-caddy` (Caddy + зібраний фронтенд) і публікує їх у GitHub Container Registry з тегами `<12 символів SHA коміту>` і `latest`.
3. Копіює `docker-compose.prod.yml` на сервер, записує новий `IMAGE_TAG` у серверний `.env`, виконує `docker compose pull` і `docker compose up -d --wait` (деплой падає, якщо контейнери не стали healthy за 3 хв). Міграції застосовує сам API під час старту.
4. Перевіряє `PUBLIC_URL/healthz`.

Секрети застосунку (`JWT_SECRET`, пароль БД, ключі VAPID, OAuth, SMTP) зберігаються лише в `/opt/tamagochi/.env` на сервері й у GitHub не потрапляють. У GitHub — лише доступ по SSH.

### Перше налаштування

1. **Сервер.** У порталі Azure: Віртуальні машини → Створити → Ubuntu Server 24.04 LTS x64 Gen2, користувач `azureuser`, вхід за SSH-ключем, порти 22, 80, 443, автовимкнення вимкнене. Підписка Azure for Students дозволяє лише кілька регіонів (у нас: Sweden Central, Switzerland North, Austria East, Belgium Central, Denmark East); архітектура лише x64.
2. **Ключ для деплою.** Локально: `ssh-keygen -t ed25519 -f ~/.ssh/tamagochi_deploy -C github-actions`, на питання про passphrase двічі Enter (GitHub Actions не зможе ввести пароль). Ключі не комітьте.
3. **Підготовка сервера** (PowerShell):
   ```powershell
   $IP = "<IP>"
   scp deploy/setup-server.sh "azureuser@${IP}:"
   $pub = Get-Content "$HOME\.ssh\tamagochi_deploy.pub"
   ssh "azureuser@$IP" "sed -i 's/\r$//' setup-server.sh && sudo NEEDRESTART_MODE=a bash setup-server.sh '$pub'"
   # swap для машин з 1 ГБ пам'яті
   ssh "azureuser@$IP" "sudo fallocate -l 2G /swapfile && sudo chmod 600 /swapfile && sudo mkswap /swapfile && sudo swapon /swapfile && echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab"
   ```
   Скрипт [deploy/setup-server.sh](deploy/setup-server.sh) ставить Docker, створює користувача `deploy`, теку `/opt/tamagochi` і вмикає фаєрвол (SSH, 80, 443).
4. **`.env` на сервері.** Створіть `/opt/tamagochi/.env` за зразком [deploy/.env.production.example](deploy/.env.production.example) (власник `deploy`, права `600`). Адреса без домену — `<IP через дефіси>.sslip.io`; `TLS_ISSUER` — справжній email (Let's Encrypt відхиляє `example.com`); секрети — `openssl rand -hex 32`.
5. **GitHub.** Settings → Secrets and variables → Actions:

   | Тип | Назва | Значення |
   |---|---|---|
   | secret | `SSH_HOST` | IP сервера |
   | secret | `SSH_USER` | `deploy` |
   | secret | `SSH_PRIVATE_KEY` | вміст `tamagochi_deploy` |
   | secret | `SSH_KNOWN_HOSTS` | рядок сервера з `~/.ssh/known_hosts` або вивід `ssh-keyscan <IP>` |
   | variable | `PUBLIC_URL` | `https://…` як у `.env` (для перевірки після деплою) |

6. **Перший деплой:** Actions → Deploy → Run workflow. Через кілька хвилин застосунок відкривається за `PUBLIC_URL`.

### Обслуговування

Тека `/opt/tamagochi` належить користувачу `deploy` і закрита для інших (там `.env` із секретами), тому з `azureuser` команди виконуються через `sudo`:

```bash
ssh azureuser@<IP>
sudo bash -c 'cd /opt/tamagochi && docker compose ps'              # стан контейнерів
sudo bash -c 'cd /opt/tamagochi && docker compose logs -f api'     # логи
# відкат на попередню версію (тег — SHA коміту, образи лишаються в GHCR)
sudo bash -c "cd /opt/tamagochi && sed -i 's/^IMAGE_TAG=.*/IMAGE_TAG=<sha>/' .env && docker compose up -d --wait"
```

Без SMTP посилання підтвердження email і скидання пароля пишуться в лог `api`: `sudo bash -c 'cd /opt/tamagochi && docker compose logs api' | grep -iE 'verification|password reset'`.

### Моніторинг доступності (NFR-REL-01)

Ціль — **≥ 99,5 % на місяць**, тобто не більше ≈ 3 год 39 хв простою за 30-денний місяць (≈ 216 хв).

| Що | Як |
|---|---|
| Що вважається «доступно» | `GET /readyz` відповідає 200 (API живий **і** PostgreSQL та Redis відповідають за 2 с) і головна сторінка `/` віддається 200. `/healthz` лишається простою перевіркою «процес живий» для healthcheck контейнера, щоб збій БД не перезапускав API по колу |
| Хто перевіряє | [.github/workflows/uptime.yml](.github/workflows/uptime.yml) — кожні 5 хв **ззовні** (з серверів GitHub), тож видно й падіння всієї VM, мережі чи сертифіката. Аварія фіксується лише після 3 невдалих спроб з інтервалом 20 с, тож рестарт контейнера під час деплою не дає хибної тривоги |
| Алерт | відкривається issue `🔴 Сервіс недоступний` з міткою `incident`, деталями (`/readyz`: яка залежність впала) і підказкою, що робити; призначається на `ALERT_ASSIGNEES`, GitHub надсилає лист їм і всім, хто стежить за репозиторієм (Watch → All Activity), плюс лист про червоний scheduled-запуск. Поки аварія триває, нові issue не створюються |
| Відновлення | наступна успішна перевірка коментує «✅ Сервіс знову доступний, простій ≈ N хв» і закриває issue |
| Звіт | [.github/workflows/availability-report.yml](.github/workflows/availability-report.yml) 1-го числа рахує доступність за минулий місяць з тривалості issue `incident` і публікує закритий issue `📊 Доступність за YYYY-MM: 99.xx % ✅/❌` (червоний запуск, якщо < 99,5 %). Вручну: Actions → Availability report → Run workflow, поле `month` (напр. `2026-12`) |
| Деплой | крок Smoke test після деплою теж перевіряє `/readyz`, тож реліз зі зламаним підключенням до БД одразу червоний |

Налаштування (один раз): Settings → Secrets and variables → Actions → **Variables**: `PUBLIC_URL` (уже є для деплою) і `ALERT_ASSIGNEES` — GitHub-логіни через кому. Розклад GitHub запускає лише з гілки `main`.

Як перевірити алерт: на сервері `sudo bash -c 'cd /opt/tamagochi && docker compose stop redis'` → `curl -s $PUBLIC_URL/readyz` дає 503 `{"checks":{"redis":"fail",…}}` → Actions → Uptime → Run workflow: з'являється issue `incident` → `docker compose start redis` → ще раз Run workflow: issue закривається з тривалістю простою.

Що тримає доступність: `restart: unless-stopped` для всіх контейнерів, healthcheck-и й `docker compose up --wait` під час деплою (реліз, що не піднявся, не замінює робочий без сигналу), автоматичні оновлення безпеки Ubuntu, щоденні бекапи (нижче). Обмеження: точність — 5 хв (GitHub може запускати розклад із запізненням); один вузол без резерву, тож простій VM Azure повністю йде в бюджет 0,5 %.

### Бекапи БД (NFR-REL-02)

| Параметр | Значення |
|---|---|
| Розклад | щодня о `BACKUP_AT` за UTC (типово 02:30 UTC = 04:30 за Києвом узимку) + одразу після старту, якщо свіжого бекапу немає |
| RPO 24 год | один повний дамп на добу; healthcheck сервісу `backup` червоний, якщо найновішому бекапу понад 25 год, і тоді деплой зупиняється на `--wait` |
| Зберігання 7 днів | 7 найновіших щоденних копій у `/opt/tamagochi/backups` (`BACKUP_KEEP`). Рахуються файли, а не дні: якщо бекапи кілька днів падали, старі копії не видаляються |
| Перевірка | кожен дамп одразу відновлюється в тимчасову базу і рахуються `users`/`pets`; у теку потрапляє лише перевірений файл |
| RTO 4 год | відновлення скриптом займає хвилини; основний час — рішення, з якої копії відновлюватись |

Сервіс `backup` у [deploy/docker-compose.prod.yml](deploy/docker-compose.prod.yml) запускає [deploy/backup.sh](deploy/backup.sh) в образі `postgres:17-alpine` (та сама версія `pg_dump`, що й у бази). Дамп у форматі `pg_dump --format=custom`. Файли доступні лише root (у них email і хеші паролів).

```bash
sudo bash -c 'cd /opt/tamagochi && docker compose ps backup'            # healthy = є свіжий перевірений бекап
sudo bash -c 'cd /opt/tamagochi && docker compose logs backup'          # журнал: start / restore check ok / done / removed
sudo ls -lh /opt/tamagochi/backups                                      # самі файли
sudo bash -c 'cd /opt/tamagochi && docker compose exec backup sh /usr/local/bin/backup.sh now'   # разовий бекап
```

**Відновлення** — [deploy/restore.sh](deploy/restore.sh): спершу робить бекап поточного стану (`pre-restore-…`), зупиняє `api` і `pet-engine`, перестворює базу з дампу, піднімає все й чекає healthcheck-ів.

```bash
sudo bash /opt/tamagochi/restore.sh                                     # список бекапів
sudo bash /opt/tamagochi/restore.sh backups/daily-2026-12-02T023000Z.dump
```

Перевірка відновлення (вручну, раз на спринт): зареєструвати тестового гравця → `backup.sh now` → видалити гравця в БД → `restore.sh` з цього файлу → гравець знову входить. Скрипт друкує, скільки секунд зайняло відновлення.

Обмеження: копії лежать на диску тієї ж VM (керований диск Azure сам зберігається в трьох копіях, але видалення VM знищить і бекапи). Позамашинну копію (Azure Blob Storage) можна додати в наступних спринтах.

### Локальна LLM на окремій VM (SCRUM-93)

Основна VM (`Standard_B2ts_v2`, 1 ГБ RAM) не вміщує модель, тому Gemma працює на окремій VM `tamagochi-llm` у тій самій підмережі. Контейнер `llm-local` із compose на сервері не вмикається (`COMPOSE_PROFILES` порожній), а pet-engine ходить до VM за приватною адресою.

| | |
|---|---|
| VM | `tamagochi-llm`, `Standard_B4als_v2` (4 vCPU = 2 фізичні ядра AMD EPYC, 8 ГБ RAM), Ubuntu 24.04, ≈ 100–115 USD/міс із кредиту Azure for Students. Більше не дозволяє квота (6 vCPU на регіон разом із prod), `Standard_F4s_v2` у Sweden Central недоступний |
| Мережа | `vnet-swedencentral-1` / `snet-swedencentral-1`, приватна адреса `172.16.0.10`, **без публічної IP**. NSG `tamagochi-llm-nsg` пускає лише TCP 11434 з `172.16.0.4` (prod), решту вхідного трафіку з мережі забороняє: в Ollama немає автентифікації |
| Налаштування | [deploy/llm-vm/cloud-init.yml](deploy/llm-vm/cloud-init.yml) ставить Docker і запускає Ollama з `gemma3:1b` (той самий сценарій, що [deploy/llm-local.sh](deploy/llm-local.sh)): модель завантажується в том `llmdata`, прогрівається й тримається в пам'яті 24 год. Контейнер має `--restart unless-stopped`, тож переживає перезавантаження VM. `qwen3:1.7b` лишається в томі як запасна |
| Керування | без SSH, через `az vm run-command invoke -g tamagochi-rg -n tamagochi-llm --command-id RunShellScript --scripts "docker logs llm-local"` |
| Prod | у `/opt/tamagochi/.env`: `LLM_PROVIDER=local`, `LLM_BASE_URL=http://172.16.0.10:11434/v1`, `LLM_MODEL=gemma3:1b` |

Чому `gemma3:1b`: `qwen3:1.7b` пише українською майже беззмістовно, а 4B-моделі на CPU не вкладаються в `LLM_TIMEOUT`. Вузьке місце — читання промпту (≈ 230 токенів українською), а не генерація; кеш Ollama спрацьовує лише на повністю однаковий промпт. Виміряно на `Standard_B4als_v2` (без кешу промпту):

| Модель | Репліка українською | Якість |
|---|---|---|
| `qwen3:1.7b` | 1,4–3,6 с | плутає, хто говорить, перелічує риси |
| `gemma3:1b` | 2,4–3,9 с | жвава, хоч і проста українська |
| `gemma3:4b` | 6–10 с (промпт ≈ 8 с) | найкраща, але ≈ половина запитів не вкладається в 8 с |
| `qwen3:4b` | 50–430 с | ігнорує `reasoning_effort: none` і витрачає всі токени на міркування |

З prod на `gemma3:1b`: 0,8–3,9 с на запит до Ollama, без таймаутів.

Створення з нуля:

```bash
az network nsg create -g tamagochi-rg -n tamagochi-llm-nsg -l swedencentral
az network nsg rule create -g tamagochi-rg --nsg-name tamagochi-llm-nsg -n allow-ollama-from-prod \
  --priority 100 --direction Inbound --access Allow --protocol Tcp \
  --source-address-prefixes 172.16.0.4/32 --destination-port-ranges 11434
az network nsg rule create -g tamagochi-rg --nsg-name tamagochi-llm-nsg -n deny-vnet-inbound \
  --priority 200 --direction Inbound --access Deny --protocol '*' \
  --source-address-prefixes VirtualNetwork --destination-port-ranges '*'
az vm create -g tamagochi-rg -n tamagochi-llm -l swedencentral --size Standard_B4als_v2 \
  --image Canonical:ubuntu-24_04-lts:server:latest \
  --vnet-name vnet-swedencentral-1 --subnet snet-swedencentral-1 --private-ip-address 172.16.0.10 \
  --public-ip-address "" --nsg tamagochi-llm-nsg --admin-username azureuser --generate-ssh-keys \
  --os-disk-size-gb 30 --custom-data deploy/llm-vm/cloud-init.yml --tags project=tamagochi role=llm-local
```

Готовність: `az vm run-command invoke … --scripts "docker logs llm-local | grep ready"` друкує `llm-local: gemma3:1b is ready`.

Щоб не витрачати кредит, VM можна зупинити: `az vm deallocate -g tamagochi-rg -n tamagochi-llm` (і `az vm start`, щоб повернути). Поки вона вимкнена, pet-engine не дістає модель і гравці отримують шаблонні репліки (FR-LLM-04).

## Команда та ролі

| Учасник | Ролі | Зона відповідальності в коді |
|---|---|---|
| Волошенко Михайло Олександрович | Scrum-майстер, бекенд-розробник, ШІ-розробник | `internal/auth`, `internal/pets`, `internal/brain`, `internal/platform`, `internal/app`; далі — `social`, `trade`, `leaderboard`, `notify`, `replica` |
| Березняцький Олександр Ігорович | Фронтенд-розробник, DevOps-інженер | `web/`, `cmd/`, `Makefile`, `.env.example`; далі — Docker Compose, CI, Caddy, деплой |
| Кертичак Павло Сергійович | Аналітик (Product Owner), тестувальник (QA) | `api/openapi.yaml`, критерії приймання, рецензування pull request'ів; далі — автотести (`tests/`) |

## Робота з Git

- `main` — стабільна гілка; після початкового коміту прямі коміти в неї заборонені (branch protection).
- Кожна задача з Jira (проєкт `SCRUM`) виконується в окремій гілці: `feature/SCRUM-<номер>-<коротка-назва>`, наприклад `feature/SCRUM-32-lazy-recompute`, `feature/SCRUM-26-web-skeleton`.
- Зміни потрапляють у `main` лише через pull request з рецензією щонайменше одного іншого учасника.
- Повідомлення комітів — у наказовому способі з ключем задачі: `SCRUM-32: add lazy pet state recomputation`.

## Ліцензія

[MIT](LICENSE)