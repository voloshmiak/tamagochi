package pets

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/voloshmiak/tamagochi/internal/brain"
	"github.com/voloshmiak/tamagochi/internal/platform/id"
	"github.com/voloshmiak/tamagochi/internal/platform/pg"
	"github.com/voloshmiak/tamagochi/internal/platform/tx"
)

func pgPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := pg.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := pg.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func pgPet(t *testing.T, pool *pgxpool.Pool) *Pet {
	t.Helper()
	ctx := context.Background()
	ownerID := id.New()
	_, err := pool.Exec(ctx,
		`INSERT INTO users (id, email, nickname, password_hash, created_at) VALUES ($1, $2, $3, $4, now())`,
		ownerID, ownerID+"@test.local", "u"+ownerID, []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, ownerID) })
	now := time.Now().UTC().Truncate(time.Microsecond)
	p, err := NewPet(id.New(), ownerID, "Barsik", "cat", brain.Traits{brain.TraitPlayful: 0.7, brain.TraitShy: 0.2}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := (PgPetRepository{Pool: pool}).Create(ctx, p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPgPetRepositoryRoundTrip(t *testing.T) {
	pool := pgPool(t)
	repo := PgPetRepository{Pool: pool}
	ctx := context.Background()
	p := pgPet(t, pool)

	if err := repo.Create(ctx, p); !errors.Is(err, ErrPetExists) {
		t.Fatalf("second Create: got %v, want ErrPetExists", err)
	}

	p.Stats.Satiety = 42.5
	p.Traits[brain.TraitGlutton] = 0.9
	p.LastActions[ActionFeed] = p.UpdatedAt
	if err := repo.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	got, err := repo.ByOwner(ctx, p.OwnerID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != p.ID || got.Name != p.Name || got.Stats != p.Stats {
		t.Fatalf("loaded %+v, want %+v", got, p)
	}
	if len(got.Traits) != 3 || got.Traits[brain.TraitGlutton] != 0.9 {
		t.Fatalf("traits = %v", got.Traits)
	}
	if !got.LastActions[ActionFeed].Equal(p.UpdatedAt) {
		t.Fatalf("last actions = %v", got.LastActions)
	}

	if _, err := repo.ByOwner(ctx, id.New()); !errors.Is(err, ErrPetNotFound) {
		t.Fatalf("ByOwner of unknown owner: got %v, want ErrPetNotFound", err)
	}
	ghost := p.Clone()
	ghost.ID = id.New()
	if err := repo.Save(ctx, ghost); !errors.Is(err, ErrPetNotFound) {
		t.Fatalf("Save of unknown pet: got %v, want ErrPetNotFound", err)
	}
}

func TestPgTxForUpdateBlocksSecondWriter(t *testing.T) {
	pool := pgPool(t)
	repo := PgPetRepository{Pool: pool}
	txm := pg.TxManager{Pool: pool}
	ctx := context.Background()
	p := pgPet(t, pool)

	locked := make(chan struct{})
	release := make(chan struct{})
	unlock := sync.OnceFunc(func() { close(release) })
	t.Cleanup(unlock)
	first := make(chan error, 1)
	go func() {
		first <- txm.WithinTx(ctx, func(ctx context.Context) error {
			pet, err := repo.ByOwnerForUpdate(ctx, p.OwnerID)
			if err != nil {
				close(locked)
				return err
			}
			close(locked)
			<-release
			pet.Stats.Satiety = 10
			return repo.Save(ctx, pet)
		})
	}()
	<-locked

	second := make(chan float64, 1)
	secondErr := make(chan error, 1)
	go func() {
		secondErr <- txm.WithinTx(ctx, func(ctx context.Context) error {
			pet, err := repo.ByOwnerForUpdate(ctx, p.OwnerID)
			if err != nil {
				return err
			}
			second <- pet.Stats.Satiety
			pet.Stats.Satiety += 5
			return repo.Save(ctx, pet)
		})
	}()

	select {
	case v := <-second:
		t.Fatalf("second transaction read satiety %v while the row was locked", v)
	case <-time.After(300 * time.Millisecond):
	}
	unlock()
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	select {
	case v := <-second:
		if v != 10 {
			t.Fatalf("second transaction read satiety %v, want 10 committed by the first", v)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("second transaction is still blocked after the first committed")
	}
	if err := <-secondErr; err != nil {
		t.Fatal(err)
	}
	got, err := repo.ByOwner(ctx, p.OwnerID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Stats.Satiety != 15 {
		t.Fatalf("satiety = %v, want 15", got.Stats.Satiety)
	}
}

func TestPgTxForUpdatePreventsLostUpdates(t *testing.T) {
	pool := pgPool(t)
	repo := PgPetRepository{Pool: pool}
	txm := pg.TxManager{Pool: pool}
	ctx := context.Background()
	p := pgPet(t, pool)

	const writers = 20
	var wg sync.WaitGroup
	errs := make(chan error, writers)
	for range writers {
		wg.Go(func() {
			errs <- txm.WithinTx(ctx, func(ctx context.Context) error {
				pet, err := repo.ByOwnerForUpdate(ctx, p.OwnerID)
				if err != nil {
					return err
				}
				pet.Stats.Mood--
				return repo.Save(ctx, pet)
			})
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	got, err := repo.ByOwner(ctx, p.OwnerID)
	if err != nil {
		t.Fatal(err)
	}
	if want := p.Stats.Mood - writers; got.Stats.Mood != want {
		t.Fatalf("mood = %v, want %v", got.Stats.Mood, want)
	}
}

func TestPgTxRollbackDiscardsChangesAndHooks(t *testing.T) {
	pool := pgPool(t)
	repo := PgPetRepository{Pool: pool}
	txm := pg.TxManager{Pool: pool}
	ctx := context.Background()
	p := pgPet(t, pool)

	boom := errors.New("boom")
	hookRan := false
	err := txm.WithinTx(ctx, func(ctx context.Context) error {
		pet, err := repo.ByOwnerForUpdate(ctx, p.OwnerID)
		if err != nil {
			return err
		}
		pet.Stats.Energy = 1
		if err := repo.Save(ctx, pet); err != nil {
			return err
		}
		tx.AfterCommit(ctx, func(context.Context) { hookRan = true })
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("WithinTx: got %v, want boom", err)
	}
	if hookRan {
		t.Fatal("after-commit hook ran for a rolled back transaction")
	}
	got, err := repo.ByOwner(ctx, p.OwnerID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Stats.Energy != p.Stats.Energy {
		t.Fatalf("energy = %v, want %v after rollback", got.Stats.Energy, p.Stats.Energy)
	}
}

func TestPgTxNestedJoinsOuterAndRunsHooksAfterCommit(t *testing.T) {
	pool := pgPool(t)
	repo := PgPetRepository{Pool: pool}
	txm := pg.TxManager{Pool: pool}
	ctx := context.Background()
	p := pgPet(t, pool)

	var hookSaw float64 = -1
	err := txm.WithinTx(ctx, func(ctx context.Context) error {
		err := txm.WithinTx(ctx, func(ctx context.Context) error {
			pet, err := repo.ByOwnerForUpdate(ctx, p.OwnerID)
			if err != nil {
				return err
			}
			pet.Stats.Cleanliness = 33
			tx.AfterCommit(ctx, func(ctx context.Context) {
				got, err := repo.ByOwner(ctx, p.OwnerID)
				if err == nil {
					hookSaw = got.Stats.Cleanliness
				}
			})
			return repo.Save(ctx, pet)
		})
		if err != nil {
			return err
		}
		if hookSaw != -1 {
			t.Error("after-commit hook ran before the outer transaction committed")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if hookSaw != 33 {
		t.Fatalf("hook saw cleanliness %v, want 33", hookSaw)
	}
}
