// Навантажувальний тест гри (k6): NFR-SC-01 (5 000 зареєстрованих, 500 одночасних) і NFR-PERF-01
// (95 % запитів REST API ≤ 300 мс при 500 одночасних користувачах).
//
// Кожен віртуальний користувач (VU) — гравець із засіяних tests/load/seed: входить один раз, а далі
// грає як у браузері: відкриває улюбленця й інвентар, іноді дивиться рейтинг і виконує дію, яка зараз
// не на кулдауні, з паузою 4–8 с між кроками (~30–40 запитів на хвилину, у межах ліміту 60/хв).
//
//	$ip = docker inspect -f "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}" tamagochi-caddy-1
//	docker run --rm --network tamagochi_default -v "${PWD}/tests/load:/load" grafana/k6:2.4.0 run -e CADDY_IP=$ip -e BASE=https://localhost /load/game.js
//
// Параметри (змінні оточення k6, -e NAME=value):
//	BASE      адреса застосунку, за замовчуванням https://localhost:8443
//	CADDY_IP  IP контейнера Caddy, якщо k6 запущено в мережі стенду
//	VUS       кількість одночасних гравців, 500
//	PLAYERS   скільки гравців засіяно, 5000 (VU беруть різних гравців з цього діапазону)
//	RAMP      розгін до VUS, 2m
//	HOLD      тривалість під повним навантаженням, 5m
//	OUT       куди записати підсумок у JSON, /load/results/summary.json
import http from "k6/http";
import { check, sleep } from "k6";
import { Counter, Rate } from "k6/metrics";
import exec from "k6/execution";

const BASE = __ENV.BASE || "https://localhost:8443";
const VUS = Number(__ENV.VUS || 500);
const PLAYERS = Number(__ENV.PLAYERS || 5000);
const OUT = __ENV.OUT || "/load/results/summary.json";

export const options = {
  insecureSkipTLSVerify: true, // локальний Caddy з tls internal
  noCookiesReset: true, // сесія (cookie) живе між ітераціями, як у браузері
  // CADDY_IP: k6 запущено в мережі стенду — localhost веде на контейнер Caddy (сертифікат і Host — localhost)
  hosts: __ENV.CADDY_IP ? { localhost: __ENV.CADDY_IP } : {},
  scenarios: {
    players: {
      executor: "ramping-vus",
      startVUs: 0,
      stages: [
        { duration: __ENV.RAMP || "2m", target: VUS },
        { duration: __ENV.HOLD || "5m", target: VUS },
        { duration: "30s", target: 0 },
      ],
      gracefulRampDown: "30s",
    },
  },
  thresholds: {
    // NFR-SC-01: система тримає 500 одночасних гравців без помилок
    http_req_failed: ["rate<0.01"],
    rate_limited: ["count==0"],
    // NFR-PERF-01: 95 % запитів REST API ≤ 300 мс — для всіх запитів разом, як у вимозі,
    // і окремо для запитів гри (без входу, який навмисно повільний через bcrypt)
    http_req_duration: ["p(95)<300"],
    "http_req_duration{kind:game}": ["p(95)<300"],
    "http_req_duration{name:POST /auth/login}": ["p(95)<1000"],
    // без порогу: лише щоб k6 рахував статистику окремо для кожного ендпоінта
    "http_req_duration{name:GET /me}": ["max>=0"],
    "http_req_duration{name:GET /pets/me}": ["max>=0"],
    "http_req_duration{name:GET /inventory}": ["max>=0"],
    "http_req_duration{name:GET /leaderboard/global}": ["max>=0"],
    "http_req_duration{name:POST /pets/me/actions}": ["max>=0"],
  },
  summaryTrendStats: ["min", "med", "avg", "p(90)", "p(95)", "p(99)", "max"],
};

// 429 з кодом rate_limited — справжнє обмеження частоти; 429 з кодом cooldown — дія, натиснута до кінця
// кулдауну (гравець бачив застарілий стан): це відповідь гри, а не збій сервера.
const rateLimited = new Counter("rate_limited");
const cooldowns = new Counter("cooldown_429");
const actionsDone = new Counter("actions_done");
const actionOK = new Rate("action_ok");

const JSON_HEADERS = { "Content-Type": "application/json" };

function email(n) {
  return `load-${String(n).padStart(5, "0")}@load.test`;
}

// Для дій 409 (закінчився предмет) і 429 cooldown — нормальні ігрові відповіді, не помилки сервера.
const actionStatuses = http.expectedStatuses({ min: 200, max: 299 }, 409, 429);

function countLimit(res) {
  if (res.status !== 429) return;
  if (String(res.body).includes('"cooldown"')) cooldowns.add(1);
  else rateLimited.add(1);
}

function req(method, path, body, name) {
  const params = { headers: JSON_HEADERS, tags: { name: name || `${method} ${path}`, kind: "game" } };
  if (method === "POST" && path === "/pets/me/actions") params.responseCallback = actionStatuses;
  const res = http.request(method, BASE + "/api/v1" + path, body ? JSON.stringify(body) : null, params);
  countLimit(res);
  return res;
}

let loggedIn = false;

function login() {
  // VU 1..500 беруть гравців, рівномірно розкиданих по всіх 5 000.
  const n = ((exec.vu.idInTest - 1) * Math.floor(PLAYERS / VUS)) % PLAYERS + 1;
  const res = http.post(BASE + "/api/v1/auth/login", JSON.stringify({ email: email(n), password: "secret123" }), {
    headers: JSON_HEADERS,
    tags: { name: "POST /auth/login", kind: "login" },
  });
  countLimit(res);
  loggedIn = check(res, { "login 200": (r) => r.status === 200 });
}

export default function () {
  if (!loggedIn) {
    login();
    if (!loggedIn) {
      sleep(5);
      return;
    }
    req("GET", "/me");
  }

  const pet = req("GET", "/pets/me");
  check(pet, { "pet 200": (r) => r.status === 200 });
  sleep(1 + Math.random());

  req("GET", "/inventory");
  if (exec.vu.iterationInScenario % 3 === 0) {
    req("GET", "/leaderboard/global");
  }
  sleep(1 + Math.random() * 2);

  // Дія, яка зараз доступна (як кнопки в інтерфейсі: на кулдауні вони неактивні).
  let cooldowns = {};
  try {
    cooldowns = pet.json("cooldowns") || {};
  } catch (_) {
    cooldowns = {};
  }
  const ready = ["feed", "play", "sleep", "wash"].filter((a) => (cooldowns[a] || 0) === 0);
  if (ready.length > 0) {
    const action = ready[Math.floor(Math.random() * ready.length)];
    const res = req("POST", "/pets/me/actions", { action }, "POST /pets/me/actions");
    // 409 — закінчились яблука чи мило, 429 cooldown — застарілий стан: звичайні ігрові ситуації
    const ok = res.status === 200 || res.status === 409 || res.status === 429;
    actionOK.add(ok);
    if (res.status === 200) actionsDone.add(1);
  }
  sleep(2 + Math.random() * 3);
}

export function handleSummary(data) {
  return {
    [OUT]: JSON.stringify(data, null, 2),
    stdout: textSummary(data),
  };
}

function ms(v) {
  return v === undefined ? "—" : `${v.toFixed(1)} мс`;
}

function textSummary(data) {
  const m = data.metrics;
  const lines = [];
  const trend = (label, key) => {
    const v = m[key] && m[key].values;
    if (!v) return;
    lines.push(
      `${label.padEnd(34)} p50 ${ms(v.med).padStart(10)}  p95 ${ms(v["p(95)"]).padStart(10)}  p99 ${ms(v["p(99)"]).padStart(10)}  max ${ms(v.max).padStart(10)}`,
    );
  };
  lines.push("");
  trend("усі запити (разом із входом)", "http_req_duration");
  trend("усі запити гри", "http_req_duration{kind:game}");
  for (const name of ["GET /me", "GET /pets/me", "GET /inventory", "GET /leaderboard/global", "POST /pets/me/actions", "POST /auth/login"]) {
    trend("  " + name, `http_req_duration{name:${name}}`);
  }
  const reqs = m.http_reqs.values;
  lines.push("");
  lines.push(`запитів: ${reqs.count} (${reqs.rate.toFixed(1)}/с), помилок: ${(m.http_req_failed.values.rate * 100).toFixed(2)} %, rate limit 429: ${m.rate_limited ? m.rate_limited.values.count : 0}, кулдаун 429: ${m.cooldown_429 ? m.cooldown_429.values.count : 0}`);
  lines.push(`дій догляду виконано: ${m.actions_done ? m.actions_done.values.count : 0}, максимум одночасних гравців: ${m.vus_max.values.max}`);
  lines.push("");
  for (const [name, t] of Object.entries(data.metrics)) {
    if (!t.thresholds) continue;
    for (const [rule, r] of Object.entries(t.thresholds)) {
      if (rule === "max>=0") continue;
      lines.push(`${r.ok ? "✓" : "✗"} ${name}: ${rule}`);
    }
  }
  return lines.join("\n") + "\n";
}
