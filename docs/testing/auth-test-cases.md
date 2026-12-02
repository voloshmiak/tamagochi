# Тест-кейси автентифікації (FR-AUTH-01, FR-AUTH-03)

> Задача: SCRUM-49 · Спринт 8 (ЛР6 «Тестування та валідація»)

Кожен тест-кейс автоматизовано. Колонка «Автотест» показує, де лежить тест. Усі тести запускаються командою `go test ./internal/auth ./internal/app` і проходять у CI (job «Backend · test»).

**Вимоги**

- **FR-AUTH-01.** Гравець реєструється за email і паролем, отримує лист і підтверджує адресу за посиланням.
- **FR-AUTH-03.** Гравець входить і виходить. Сесія тримається в httpOnly-cookie й оновлюється автоматично.
- Пов'язані нефункціональні вимоги: **NFR-SEC-02** (паролі в bcrypt), **NFR-SEC-03** (JWT у cookie httpOnly/Secure/SameSite; access 15 хв, refresh 30 днів із ротацією), **NFR-SEC-04** (5 невдалих входів за 15 хв), **NFR-SEC-05** (валідація за OpenAPI, CSRF).

**Рівні тестування**

- **Юніт** — `auth.Service` на in-memory адаптерах із керованим годинником.
- **Компонент** — HTTP-хендлери auth через `httptest`.
- **Система** — повністю зібраний API (`app.New`, без БД): справжній роутер, валідація за `api/openapi.yaml`, CSRF, rate limit, middleware автентифікації. Клієнт — `http.Client` із cookie jar, як браузер.

## FR-AUTH-01 — реєстрація й підтвердження email

| ID | Рівень | Передумова / кроки | Очікуваний результат | Автотест |
|---|---|---|---|---|
| TC-AUTH-01 | Юніт | Зареєструватися з `"  Misha@Example.COM "` і нікнеймом `"  misha  "` | Користувача створено; email у нижньому регістрі без пробілів, нікнейм обрізано; `emailVerified=false`; аватар за замовчуванням; пароль збережено як bcrypt-хеш (`$2…`), а не відкритим текстом | `internal/auth/register_login_test.go` `TestRegister_CreatesUnverifiedUser` |
| TC-AUTH-02 | Юніт | Зареєструватися | Надіслано рівно один лист із посиланням `…/auth/verify?token=<випадковий токен ≥ 32 символи>` | `TestRegister_SendsVerificationLink` |
| TC-AUTH-03 | Юніт | Реєстрація з невалідними даними: email без `@`, порожній email, пароль < 8 символів, пароль > 72 байт, нікнейм < 3 або > 20 символів, нікнейм із керуючим символом | `ErrInvalid` (HTTP 400), лист не надсилається | `TestRegister_Validation` |
| TC-AUTH-04 | Юніт | Пароль рівно 8 символів, рівно 72 байти, кирилицею | Реєстрація успішна (граничні значення) | `TestRegister_PasswordBoundaries` |
| TC-AUTH-05 | Юніт | Повторна реєстрація з тим самим email в іншому регістрі; з тим самим нікнеймом в іншому регістрі | `ErrEmailTaken` / `ErrNicknameTaken` (HTTP 409), другий лист не надсилається | `TestRegister_Duplicates` |
| TC-AUTH-06 | Юніт | Поштовий сервер недоступний під час реєстрації | Акаунт усе одно створено, помилку записано в лог | `TestRegister_MailFailureDoesNotBlockRegistration` |
| TC-AUTH-07 | Юніт | Перейти за посиланням із листа, потім перейти вдруге | Перший раз `emailVerified=true`; посилання одноразове, вдруге — `ErrVerificationInvalid` | `TestVerifyEmail` |
| TC-AUTH-08 | Юніт | Неіснуючий токен; токен через 48 год після реєстрації | `ErrVerificationInvalid`, email не підтверджено | `TestVerifyEmail_InvalidOrExpired` |
| TC-AUTH-09 | Юніт | Токен за 1 с до закінчення 48 год | Підтвердження успішне (гранична умова) | `TestVerifyEmail_ValidJustBeforeExpiry` |
| TC-AUTH-19 | Компонент | `POST /auth/register`: валідні дані; дубль email; короткий пароль; зламаний JSON; невідоме поле | 201 з користувачем без пароля й хеша, cookie не ставляться; 409 `conflict`; 400 `invalid` ×3 | `internal/auth/handler_test.go` `TestHandler_Register` |
| TC-AUTH-20 | Компонент | `GET /auth/verify?token=…` двічі | 303 → `/?verified=1`, потім 303 → `/?verified=0` | `TestHandler_VerifyEmailRedirects` |

## FR-AUTH-03 — вхід, вихід, оновлення сесії

| ID | Рівень | Передумова / кроки | Очікуваний результат | Автотест |
|---|---|---|---|---|
| TC-AUTH-10 | Юніт | Увійти з email `"  A@B.CO "` (інший регістр, пробіли) і правильним паролем | Вхід успішний; access- і refresh-токени належать цьому користувачу; access діє 15 хв, refresh — 30 днів; refresh одразу придатний до оновлення сесії | `TestLogin_IssuesSession` |
| TC-AUTH-11 | Юніт | Увійти до підтвердження email | Вхід дозволено, `emailVerified=false` | `TestLogin_UnverifiedEmailCanLogIn` |
| TC-AUTH-12 | Юніт | Невірний пароль; невідомий email; порожній пароль | `ErrInvalidCredentials` (HTTP 401), токени не видаються; повідомлення для невідомого email і невірного пароля однакове (не можна перевірити, хто зареєстрований) | `TestLogin_WrongCredentialsLookTheSame` |
| TC-AUTH-13 | Юніт | Вхід паролем в акаунт, створений через Google/GitHub (без пароля) | `ErrInvalidCredentials` | `TestLogin_OAuthOnlyAccountHasNoPassword` |
| TC-AUTH-14 | Юніт | 5 невдалих входів, потім вхід із правильним паролем; вхід в інший акаунт; вхід через 15 хв | 6-та спроба блокується (`ErrRateLimited`, Retry-After 15 хв); інший акаунт не заблоковано; через 15 хв вхід успішний | `TestLogin_LockoutAfterFiveFailures` |
| TC-AUTH-15 | Юніт | 4 невдалі входи → успішний вхід → ще 4 невдалі → вхід | Успішний вхід обнуляє лічильник, блокування не настає | `TestLogin_SuccessResetsFailureCounter` |
| TC-AUTH-16 | Юніт | Перевірити access-токен через 14:59 і через 15:01 | До 15 хв дійсний, після — ні; refresh тієї ж сесії ще працює | `TestAccessToken_ExpiresAfter15Minutes` |
| TC-AUTH-17 | Юніт | Токен, підписаний іншим ключем; refresh-токен замість access | Обидва відхилено | `TestTokens_ForgedOrWrongType` |
| TC-AUTH-18 | Юніт | Оновити сесію після видалення акаунта | `ErrInvalidCredentials` | `TestRefresh_DeletedUser` |
| — | Юніт | Оновлення сесії; повторне використання старого refresh; вихід з одного пристрою; прострочений refresh; access замість refresh | Refresh щоразу змінюється; повторне використання вбиває всю сесію; інші сесії живуть; прострочений і access відхилено | `internal/auth/service_test.go` (`TestRefresh_*`, `TestLogout_*`, наявні з FR-AUTH-03) |
| TC-AUTH-21 | Компонент | `POST /auth/login` у dev- і prod-режимі | 200; cookie `access_token` (Path `/`) і `refresh_token` (Path `/api/v1/auth`) з `HttpOnly`, `SameSite=Strict`, `Secure` лише в prod; терміни 15 хв / 30 днів; токенів немає в тілі відповіді | `TestHandler_LoginSetsSessionCookies` |
| TC-AUTH-22 | Компонент | `POST /auth/login` з невірним паролем; зламаний JSON | 401 `unauthorized` без cookie; 400 | `TestHandler_LoginFailure` |
| TC-AUTH-23 | Компонент | `POST /auth/refresh` з cookie; повторно зі старим cookie | 204 і нові cookie; повторно — 401 і cookie очищено | `TestHandler_RefreshRotatesCookies` |
| TC-AUTH-24 | Компонент | `POST /auth/refresh` без cookie | 401 | `TestHandler_RefreshWithoutCookie` |
| TC-AUTH-25 | Компонент | `POST /auth/logout` із сесією; refresh після виходу; logout без сесії | 204 і обидва cookie прострочено; refresh — 401; logout без сесії — 204 | `TestHandler_LogoutClearsCookies` |
| TC-AUTH-26 | Компонент | `GET /me` автентифікованим користувачем | 200, дані цього користувача | `TestHandler_GetMe` |

## Системні сценарії (повний API)

| ID | Кроки | Очікуваний результат | Автотест |
|---|---|---|---|
| TC-AUTH-27 | `GET /me` → реєстрація → посилання з листа (двічі) → вхід → `GET /me` → refresh → `GET /me` → logout → `GET /me` → refresh | 401 → 201 → 303 `?verified=1` / `?verified=0` → 200 → 200 (`emailVerified: true`) → 204 з новим refresh-cookie → 200 → 204 → 401 → 401 | `internal/app/auth_flow_test.go` `TestAuthFlow_EndToEnd` |
| TC-AUTH-28 | Вхід → минає 16 хв → `GET /me` → refresh → `GET /me` | 401 (access прострочено) → 204 → 200: сесія відновлюється без повторного входу | `TestAuthFlow_AccessExpiresRefreshRestores` |
| TC-AUTH-29 | Реєстрація з email `nope`; без нікнейма; дубль email; невірний пароль; вхід із `Sec-Fetch-Site: cross-site`; вхід з `Origin: https://evil.test` | 400 (валідатор OpenAPI) ×2; 409; 401; 403 ×2 (CSRF); жоден запит не ставить cookie | `TestAuthFlow_RejectedRequests` |
| TC-AUTH-30 | 5 входів із невірним паролем → вхід із правильним → через 15 хв ще раз | 401 ×5 → 429 `rate_limited`, `Retry-After: 900` → 200 | `TestAuthFlow_LoginLockout` |
| TC-AUTH-31 | Реєстрація, вхід, `GET /me` | Жодна відповідь не містить пароля, bcrypt-хеша чи refresh-токена | `TestAuthFlow_NoSecretsInResponses` |

## Що перевіряється вручну

Ці частини автотестами не покриваються, бо потребують зовнішніх сервісів:

- **Справжній лист у Mailpit.** `docker compose up`, реєстрація на http://localhost:8080, лист видно в Mailpit на http://localhost:8025, посилання з нього веде на `/?verified=1`.
- **Автоматичне оновлення сесії у фронтенді.** У DevTools → Application → Cookies видно `access_token` і `refresh_token` з позначкою HttpOnly. Якщо видалити `access_token`, наступний запит гри сам викличе `POST /auth/refresh`, і гравець не вилетить із гри.
