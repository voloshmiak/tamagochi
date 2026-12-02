# NFR-CMP-01: сумісність з браузерами

> Задача: SCRUM-108 · Спринт 8 (ЛР6 «Тестування та валідація»)

**Вимога:** застосунок працює в останніх двох версіях Chrome, Firefox, Safari та Edge, а також в iOS Safari 16.4+.

## Чому нижня межа — Safari 16.4

Стилі зібрані на Tailwind CSS v4. Він використовує каскадні шари (`@layer`), `@property`, `color-mix()` та кольори `oklch()`. Усе це є в Chrome/Edge 111+, Firefox 128+ і Safari 16.4+. Отже, iOS Safari 16.4 — найстаріший браузер, у якому інтерфейс виглядає так, як задумано. JavaScript збирається під `es2020` (`vite.config.ts`), тож за синтаксисом запас ще більший.

Web push в iOS Safari 16.4+ працює лише тоді, коли сайт додано на головний екран. Коли браузер push не підтримує, у щоденнику з'являється напис «Цей браузер не підтримує push-сповіщення», а решта гри працює як звичайно.

## Автотести

Файл `web/e2e/compat.spec.ts` (Playwright). Перед тестами Playwright сам запускає API (`go run ./cmd/api`, `APP_ENV=dev`, сховища в пам'яті) і продакшн-збірку фронтенду (`vite build` + `vite preview`). Отже, перевіряється саме той бандл, який отримують користувачі.

| Тест | Що перевіряє |
|---|---|
| register, create a pet and take care of it | Реєстрація → створення улюбленця → «Погратися» і «Погодувати» змінюють показники і вмикають кулдаун → WebSocket `/api/v1/ws` відкрито → після перезавантаження стан зберігся. У консолі немає помилок JS |
| styles and browser APIs the app relies on are available | `oklch()`, `color-mix()`, `@property`, `:has()`, `@layer`, `WebSocket`, `matchMedia(...).addEventListener`, `crypto.randomUUID`, `Intl` з часовим поясом, `structuredClone`. Кнопки мають фон, шрифт Nunito підвантажився |
| the home screen fits a 360 px wide screen | На екрані шириною 360 px немає горизонтальної прокрутки |
| diary › the diary explains when push notifications are unavailable | Щоденник відкривається; якщо браузер не має `PushManager`, видно пояснення |
| without a service worker › refetching keeps the typed pet name… | Поки гравець вводить ім'я улюбленця, повторний запит `/pets/me` (повернення на вкладку, відкриття WebSocket) не стирає введене. Пізня відповідь 404 не повертає форму створення, коли улюбленець уже є |
| without a service worker › refetching the session keeps what was typed… | Повторний запит `/me` не стирає email у формі входу |

Запуск: `cd web && npm run e2e` (усі профілі) або `npx playwright test --project=webkit`. Перед першим запуском: `npx playwright install chromium firefox webkit`.

У CI (job «Web · browsers») на кожен PR проганяються профілі `chromium`, `firefox`, `webkit`, `mobile-safari`, `mobile-chrome`. Звіт зберігається як артефакт `playwright-report`.

## Результати (2 грудня 2026, Windows 11)

| Профіль Playwright | Браузер / рушій | Версія | Результат |
|---|---|---|---|
| `chrome` | Google Chrome (встановлений) | 158 | 6/6 ✅ |
| `chromium` | Chromium (найновіший, = наступна версія Chrome) | 159 | 6/6 ✅ |
| `msedge` | Microsoft Edge (встановлений) | 147 | 6/6 ✅ |
| `moz-firefox` | Mozilla Firefox (встановлений, керується через WebDriver BiDi) | 160.0.1 | 6/6 ✅ |
| `firefox` | Firefox від Playwright | 159 | 6/6 ✅ |
| `webkit` | WebKit (рушій Safari 27.2) | 27.2 | 6/6 ✅ |
| `mobile-safari` | WebKit з емуляцією iPhone 14 (390×664, touch) | 27.2 | 6/6 ✅ |
| `mobile-chrome` | Chromium з емуляцією Pixel 7 | 159 | 6/6 ✅ |

Разом 48 тестів, два прогони поспіль без жодного падіння.

## Що знайшли й виправили

1. **Форма стирала введене.** React Query v5 перед повторним запитом без даних переводить його в стан `pending`. `App` і `HomePage` у цей момент рендерили порожнє місце, форма розмонтовувалась, і введений текст зникав. Це ставалося, коли гравець повертався на вкладку (наприклад, після менеджера паролів) або коли відкривався WebSocket. Виправлення: `api.me` повертає `null` на 401, а `api.myPet` — `null` на 404. Відсутність сесії чи улюбленця стала звичайними даними, а не помилкою. Перед збереженням нового улюбленця запит `["pet"]`, що ще виконується, скасовується, тож пізня відповідь 404 не повертає форму створення.
2. **Необроблена помилка push у Firefox.** `pushManager.getSubscription()` відхиляється, коли push-сервіс недоступний. Тепер щоденник показує «не підтримує push» замість необробленої помилки.

## Обмеження перевірки

- Справжнього Safari на macOS чи iPhone у команди немає. Safari перевірено рушієм WebKit від Playwright (та сама версія рушія), а iOS — його емуляцією. Перед релізом варто пройти сценарій вручну на iPhone з iOS 16.4.
- У WebKit від Playwright виклик `pushManager.getSubscription()` з активним service worker «заморожує» сторінку (у Safari такого немає). Тому тест щоденника у профілях WebKit іде без service worker.
- У `moz-firefox` (BiDi) Playwright вводить не-латинські символи так, що React не бачить зміни. Тому в цьому профілі імена улюбленців латинські. Кирилицю в іменах перевіряють решта сім профілів.
- Встановлений Edge 147 відстає від актуальної версії. Рушій той самий, що в Chrome, і Chrome 158/159 перевірено.
