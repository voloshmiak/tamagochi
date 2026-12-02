package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"
)

// uiRefreshWindow — вікно перечитування рейтингу у фронтенді (web/src/features/leaderboard/live.ts):
// у найгіршому випадку панель перечитується через 3 с після події.
const uiRefreshWindow = 3 * time.Second

// TC-PERF-04-01: після дії рейтинг іншого гравця оновлюється ≤ 5 с (NFR-PERF-04, FR-LB-03).
// Перевіряємо дві складові: подія leaderboard.updated доходить до WebSocket, і після неї API вже
// віддає новий рахунок. Разом із вікном UI 3 с найгірший випадок має вкладатися в 5 с.
func TestLatency_LeaderboardUpdate(t *testing.T) {
	observer, _, _ := newAPI(t)
	observer.signUp("watcher")
	ws := observer.dialWS()
	ws.subscribe("leaderboard")

	const owners = 5
	var delivery, visible []time.Duration
	for i := range owners {
		o := observer.session()
		id := o.signUp(fmt.Sprintf("racer%d", i))
		o.send("POST", "/api/v1/friends/requests", `{"nickname":"watcher"}`).want(t, http.StatusCreated, "friend request")
		observer.send("POST", "/api/v1/friends/requests/"+id+"/accept", "").want(t, http.StatusNoContent, "accept")

		for _, action := range []string{"feed", "play", "sleep", "wash"} {
			start := time.Now()
			o.send("POST", "/api/v1/pets/me/actions", `{"action":"`+action+`"}`).want(t, http.StatusOK, action)
			var change struct {
				UserID string `json:"userId"`
				Score  int    `json:"score"`
			}
			e := ws.next(2*time.Second, func(e wsEvent) bool {
				return e.Type == "leaderboard.updated" && json.Unmarshal(e.Data, &change) == nil && change.UserID == id
			})
			delivery = append(delivery, e.at.Sub(start))

			// Одразу після події рейтинг друзів уже містить новий рахунок — повторних запитів не треба.
			board := observer.send("GET", "/api/v1/leaderboard/friends", "")
			board.want(t, http.StatusOK, "friends leaderboard")
			if !hasScore(board.raw, id, change.Score) {
				t.Fatalf("friends leaderboard right after the event has no score %d for %s: %s", change.Score, id, board.raw)
			}
			visible = append(visible, time.Since(start))
		}
	}

	worst := slices.Max(visible) + uiRefreshWindow
	t.Logf("leaderboard: %d samples, event p95 %v, board updated max %v, worst case with the 3 s UI window %v",
		len(delivery), p95(delivery), slices.Max(visible), worst)
	if worst > 5*time.Second {
		t.Errorf("worst-case leaderboard update %v, NFR-PERF-04 requires ≤ 5 s", worst)
	}
}

func hasScore(raw, id string, score int) bool {
	var b struct {
		Entries []struct {
			Score  int `json:"score"`
			Player struct {
				ID string `json:"id"`
			} `json:"player"`
		} `json:"entries"`
	}
	if json.Unmarshal([]byte(raw), &b) != nil {
		return false
	}
	for _, e := range b.Entries {
		if e.Player.ID == id {
			return e.Score >= score
		}
	}
	return false
}
