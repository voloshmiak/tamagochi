// Команда realtime вимірює затримку подій реального часу на запущеному стенді (Docker Compose або prod)
// так, як їх бачить гравець у браузері: HTTPS-запит дії → подія у WebSocket іншого гравця.
//
//	go run ./tests/realtime -base https://localhost:8443 -insecure -scenario friend
//
// Сценарії:
//
//	friend       NFR-PERF-03 (FR-SOC-04): стан улюбленця друга приходить через WebSocket ≤ 1 с
//	leaderboard  NFR-PERF-04 (FR-LB-03): після дії рейтинг у панелі іншого гравця оновлюється ≤ 5 с
//
// Кожен вимір — окремий гравець-власник і одна дія догляду: дії мають кулдауни, тому для N замірів
// інструмент реєструє N/4 власників (по 4 дії кожен). Реєстрація з однієї IP-адреси впирається в rate
// limit 60 запитів/хв, тож на локальному стенді запускайте API з RATE_LIMIT_PER_MINUTE=100000.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

type options struct {
	base     string
	origin   string
	insecure bool
	samples  int
	gap      time.Duration
	out      string
}

// sample — один вимір: скільки минуло від надсилання дії до події в WebSocket.
type sample struct {
	request time.Duration // відповідь API на дію
	event   time.Duration // від надсилання дії до події у WebSocket спостерігача
	visible time.Duration // від надсилання дії до оновлених даних на екрані спостерігача (0 — не вимірюється)
}

type scenario struct {
	name      string
	title     string
	threshold time.Duration
	// visible — поріг перевіряється для «оновлено на екрані», а не для самої події
	visible bool
	run     func(ctx context.Context, o options) ([]sample, error)
}

var scenarios = map[string]scenario{
	"friend": {
		name:      "friend",
		title:     "NFR-PERF-03: стан улюбленця друга через WebSocket",
		threshold: time.Second,
		run:       runFriend,
	},
	"leaderboard": {
		name:      "leaderboard",
		title:     "NFR-PERF-04: оновлення рейтингу після дії",
		threshold: 5 * time.Second,
		visible:   true,
		run:       runLeaderboard,
	},
}

var actions = []string{"feed", "play", "sleep", "wash"}

func main() {
	var o options
	name := flag.String("scenario", "friend", "сценарій: "+strings.Join(names(), ", "))
	flag.StringVar(&o.base, "base", "https://localhost:8443", "адреса застосунку")
	flag.StringVar(&o.origin, "origin", "", "заголовок Origin для WebSocket (за замовчуванням — base)")
	flag.BoolVar(&o.insecure, "insecure", false, "не перевіряти TLS-сертифікат (локальний Caddy з tls internal)")
	flag.IntVar(&o.samples, "samples", 100, "кількість замірів")
	flag.DurationVar(&o.gap, "gap", 50*time.Millisecond, "пауза між діями")
	flag.StringVar(&o.out, "out", "", "дописати результат у Markdown-файл")
	flag.Parse()
	if o.origin == "" {
		o.origin = strings.TrimRight(o.base, "/")
	}
	sc, ok := scenarios[*name]
	if !ok {
		fmt.Fprintf(os.Stderr, "невідомий сценарій %q\n", *name)
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	fmt.Printf("%s\n%s, %d замірів\n\n", sc.title, o.base, o.samples)
	samples, err := sc.run(ctx, o)
	if err != nil && len(samples) == 0 {
		fmt.Fprintln(os.Stderr, "помилка:", err)
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "зупинено після %d замірів: %v\n", len(samples), err)
	}
	r := summarize(sc, samples)
	fmt.Print(r.text())
	if o.out != "" {
		if err := appendFile(o.out, r.markdown(o.base)); err != nil {
			fmt.Fprintln(os.Stderr, "запис результату:", err)
		}
	}
	if !r.pass || err != nil {
		os.Exit(1)
	}
}

func names() []string {
	out := make([]string, 0, len(scenarios))
	for n := range scenarios {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// runFriend: спостерігач дружить з власниками й підписаний на їхніх улюбленців;
// кожна дія власника має з'явитися у WebSocket спостерігача.
func runFriend(ctx context.Context, o options) ([]sample, error) {
	run := runID()
	observer := newPlayer(o.base, o.origin, "obs"+run, o.insecure)
	if err := observer.signUp("secret123"); err != nil {
		return nil, fmt.Errorf("observer: %w", err)
	}
	owners, petIDs, err := makeOwners(o, run, (o.samples+len(actions)-1)/len(actions))
	if err != nil {
		return nil, err
	}
	for _, ow := range owners {
		if err := ow.befriend(observer); err != nil {
			return nil, fmt.Errorf("befriend: %w", err)
		}
	}
	ws, err := observer.openStream(ctx)
	if err != nil {
		return nil, err
	}
	defer ws.close()
	for _, ow := range owners {
		if err := ws.subscribe(ctx, "pet:"+ow.id); err != nil {
			return nil, fmt.Errorf("subscribe to %s: %w", ow.nickname, err)
		}
	}

	var out []sample
	for _, action := range actions {
		for i, ow := range owners {
			if len(out) == o.samples {
				return out, nil
			}
			start := time.Now()
			if _, err := ow.do("POST", "/pets/me/actions", map[string]string{"action": action}, nil); err != nil {
				return out, err
			}
			answered := time.Since(start)
			e, err := ws.next(10*time.Second, func(e event) bool {
				return e.Type == "pet.updated" && strings.Contains(string(e.Data), `"id":"`+petIDs[i]+`"`)
			})
			if err != nil {
				return out, fmt.Errorf("%s %s: %w", ow.nickname, action, err)
			}
			out = append(out, sample{request: answered, event: e.At.Sub(start)})
			time.Sleep(o.gap)
		}
	}
	return out, nil
}

// makeOwners реєструє n гравців з улюбленцями й повертає id їхніх улюбленців.
func makeOwners(o options, run string, n int) ([]*player, []string, error) {
	owners := make([]*player, 0, n)
	petIDs := make([]string, 0, n)
	for i := range n {
		p := newPlayer(o.base, o.origin, fmt.Sprintf("o%s%03d", run, i), o.insecure)
		if err := p.signUp("secret123"); err != nil {
			return nil, nil, fmt.Errorf("owner %d: %w", i, err)
		}
		var pet struct {
			ID string `json:"id"`
		}
		if _, err := p.do("GET", "/pets/me", nil, &pet); err != nil {
			return nil, nil, err
		}
		owners = append(owners, p)
		petIDs = append(petIDs, pet.ID)
	}
	return owners, petIDs, nil
}

// runID — короткий випадковий префікс нікнеймів, щоб повторні запуски не конфліктували.
func runID() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func appendFile(path, text string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(text)
	return err
}
