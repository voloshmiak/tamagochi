// Команда seed засіює базу гравцями для навантажувального тесту (NFR-SC-01: 5 000 зареєстрованих).
//
//	go run ./tests/load/seed -db postgres://tamagochi:tamagochi@localhost:5432/tamagochi -n 5000
//
// Кожен гравець — load-00001@load.test … з паролем secret123, улюбленцем і стартовим інвентарем,
// так само як після реєстрації й створення улюбленця через API. Запис іде напряму в PostgreSQL:
// через API реєстрація 5 000 гравців займала б кілька хвилин лише на bcrypt і впиралася б у rate limit.
// Повторний запуск нічого не дублює (ON CONFLICT DO NOTHING).
//
// Прибирання: -clean видаляє лише засіяних гравців (email load-…@load.test); улюбленці, інвентар та
// інші їхні дані зникають каскадно (ON DELETE CASCADE), решта бази не змінюється. На тестовому стенді
// простіше видалити його разом із даними: docker compose down -v. На prod засів не запускайте.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

const password = "secret123"

var starterItems = map[string]int{"apple": 5, "fish": 2, "soap": 2, "ball": 1}

func main() {
	dsn := flag.String("db", "postgres://tamagochi:tamagochi@localhost:5432/tamagochi?sslmode=disable", "PostgreSQL URL")
	n := flag.Int("n", 5000, "скільки гравців засіяти")
	clean := flag.Bool("clean", false, "видалити засіяних гравців замість засіву")
	flag.Parse()
	if *clean {
		if err := cleanup(context.Background(), *dsn); err != nil {
			fmt.Fprintln(os.Stderr, "clean:", err)
			os.Exit(1)
		}
		return
	}
	if err := seed(context.Background(), *dsn, *n); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func email(i int) string    { return fmt.Sprintf("load-%05d@load.test", i) }
func nickname(i int) string { return fmt.Sprintf("load%05d", i) }

func seed(ctx context.Context, dsn string, n int) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	// Один хеш на всіх: той самий bcrypt (cost 10), що й у застосунку, але рахуємо його один раз.
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	start := time.Now()

	const batchSize = 500
	for from := 1; from <= n; from += batchSize {
		batch := &pgx.Batch{}
		for i := from; i < min(from+batchSize, n+1); i++ {
			userID, petID := newID(), newID()
			batch.Queue(`INSERT INTO users (id, email, nickname, password_hash, email_verified, created_at)
				VALUES ($1, $2, $3, $4, true, $5) ON CONFLICT DO NOTHING`, userID, email(i), nickname(i), hash, now)
			// Решта рядків прив'язується до користувача за email, тож повторний запуск безпечний.
			batch.Queue(`INSERT INTO pets (id, owner_id, name, appearance, satiety, mood, energy, cleanliness, born_at, updated_at)
				SELECT $1, id, $2, 'cat', 80, 80, 80, 80, $3, $3 FROM users WHERE email = $4 ON CONFLICT DO NOTHING`,
				petID, fmt.Sprintf("Pet%05d", i), now.Add(-48*time.Hour), email(i))
			batch.Queue(`INSERT INTO inventories (owner_id) SELECT id FROM users WHERE email = $1 ON CONFLICT DO NOTHING`, email(i))
			for item, qty := range starterItems {
				batch.Queue(`INSERT INTO inventory_items (owner_id, item_id, quantity)
					SELECT id, $2, $3 FROM users WHERE email = $1 ON CONFLICT DO NOTHING`, email(i), item, qty)
			}
		}
		if err := conn.SendBatch(ctx, batch).Close(); err != nil {
			return fmt.Errorf("batch from %d: %w", from, err)
		}
	}

	var users, pets int
	if err := conn.QueryRow(ctx, `SELECT (SELECT count(*) FROM users), (SELECT count(*) FROM pets)`).Scan(&users, &pets); err != nil {
		return err
	}
	fmt.Printf("seeded %d players in %v; database now has %d users and %d pets\n", n, time.Since(start).Round(time.Millisecond), users, pets)
	return nil
}

func cleanup(ctx context.Context, dsn string) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	tag, err := conn.Exec(ctx, `DELETE FROM users WHERE email LIKE 'load-%@load.test'`)
	if err != nil {
		return err
	}
	fmt.Printf("removed %d seeded players\n", tag.RowsAffected())
	return nil
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
