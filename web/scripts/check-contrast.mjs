// Аудит контрастності за WCAG 2.1 AA (NFR-USA-04): npm run contrast
// Кольори беруться з @theme у src/styles.css, тож зміна токена одразу перевіряється.
// Список пар — це всі поєднання «текст/елемент на фоні», які є в компонентах.
// Пороги: звичайний текст 4.5:1 (1.4.3), великий текст (≥ 24px або ≥ 18.66px жирний) 3:1,
// межі полів, перемикачі та інші елементи інтерфейсу 3:1 (1.4.11).
import { readFileSync } from "node:fs";

const css = readFileSync(new URL("../src/styles.css", import.meta.url), "utf8");
const theme = Object.fromEntries([...css.matchAll(/--color-([\w-]+):\s*(#[0-9a-f]{6})/gi)].map((m) => [m[1], m[2]]));
theme.white = "#ffffff";

const hex = (c) => {
  const v = theme[c] ?? c;
  if (!/^#[0-9a-f]{6}$/i.test(v)) throw new Error(`unknown color ${c}`);
  return [1, 3, 5].map((i) => parseInt(v.slice(i, i + 2), 16));
};
// "lilac/40" — колір з прозорістю 40% поверх under
const solid = (c, under = "white") => {
  const [name, alpha] = c.split("/");
  const rgb = hex(name);
  if (!alpha) return rgb;
  const a = Number(alpha) / 100;
  const base = solid(under);
  return rgb.map((v, i) => Math.round(v * a + base[i] * (1 - a)));
};
const luminance = (rgb) => {
  const [r, g, b] = rgb.map((v) => {
    const c = v / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const ratio = (a, b) => {
  const [l1, l2] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (l1 + 0.05) / (l2 + 0.05);
};

const MIN = { text: 4.5, large: 3, ui: 3 };

// [що, колір, фон, тип, де, підкладка]; фон із прозорістю накладається на підкладку (типово біла картка)
const pairs = [
  ["Основний текст", "ink", "canvas", "text", "body"],
  ["Основний текст на картці", "ink", "white", "text", ".card"],
  ["Неактивна вкладка", "ink/80", "canvas", "text", "Header"],
  ["Текст на кнопці", "ink", "coral", "text", ".chunky bg-coral"],
  ["Текст на кнопці", "ink", "mint", "text", ".chunky bg-mint"],
  ["Текст на кнопці", "ink", "lilac", "text", ".chunky bg-lilac"],
  ["Текст на кнопці", "white", "lilac-deep", "text", ".chunky bg-lilac-deep, OfflineBanner"],
  ["Скриня турботи", "ink", "coral/70", "text", "Quests"],
  ["Підказка, дата, порожній стан", "muted", "white", "text", "text-muted у картках"],
  ["Підказка на фоні сторінки", "muted", "canvas", "text", "Header, Toggle"],
  ["Підвал", "muted", "white/60", "text", "Footer", "canvas"],
  ["Плейсхолдер поля", "muted", "white", "text", ".field::placeholder"],
  ["Помилка, ціна", "coral-deep", "white", "text", "role=alert, Shop"],
  ["Помилка на фоні сторінки", "coral-deep", "canvas", "text", "AuthForm, HomePage"],
  ["Ціна в магазині", "coral-deep", "cream", "text", "ShopPage"],
  ["Стан «потрібна турбота»", "coral-deep", "blush", "text", "FriendList"],
  ["Успіх, «запит надіслано»", "mint-deep", "white", "text", "Shop, FriendsPanel"],
  ["Нікнейм, стан «чудово»", "mint-deep", "mint", "text", "Header, HomePage, FriendList"],
  ["Посилання", "lilac-deep", "white", "text", "AuthForm, GameShell"],
  ["Риса характеру, стан «нормально»", "lilac-deep", "lilac/50", "text", "HomePage, FriendList"],
  ["Назва гри «Тамагочі»", "coral-deep", "canvas", "large", "Header (text-2xl)"],
  ["Межа поля вводу", "lilac-mid", "white", "ui", ".field"],
  ["Перемикач вимкнено", "lilac-mid", "canvas", "ui", "Toggle"],
  ["Перемикач увімкнено", "mint-deep", "canvas", "ui", "Toggle"],
  ["Повзунок перемикача", "white", "lilac-mid", "ui", "Toggle"],
  ["Рамка фокуса", "lilac-deep", "canvas", "ui", ":focus-visible"],
];

let failed = 0;
console.log("| Що | Колір / фон | Контраст | Поріг | |");
console.log("|---|---|---|---|---|");
for (const [what, fg, bg, kind, where, under = "white"] of pairs) {
  const back = solid(bg, under);
  const r = ratio(solid(fg, bg), back);
  const ok = r >= MIN[kind];
  if (!ok) failed++;
  console.log(`| ${what} (${where}) | \`${fg}\` / \`${bg}\` | ${r.toFixed(2)}:1 | ${MIN[kind]}:1 | ${ok ? "✅" : "❌"} |`);
}
console.log();
if (failed) {
  console.error(`${failed} pair(s) below WCAG 2.1 AA`);
  process.exit(1);
}
console.log(`All ${pairs.length} pairs pass WCAG 2.1 AA`);