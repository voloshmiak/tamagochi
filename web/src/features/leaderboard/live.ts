import { useEffect, useSyncExternalStore } from "react";
import type { QueryClient } from "@tanstack/react-query";
import type { FriendsLeaderboard, Leaderboard } from "../../api/client";
import { isSocketOpen, onSocketChange, watchTopic } from "../realtime/topics";

export const LEADERBOARD_TOPIC = "leaderboard";
export const GLOBAL_LEADERBOARD_KEY = ["leaderboard", "global"] as const;
export const FRIENDS_LEADERBOARD_KEY = ["leaderboard", "friends"] as const;

const REFRESH_WINDOW = 3000;
const FALLBACK_POLL = 5000;
const TOP_SIZE = 100;

export type ScoreChange = { userId: string; score: number };

type Board = "global" | "friends";

const pending = new Set<Board>();
let lastRefresh = 0;
let timer: number | undefined;

function globalRelevant(qc: QueryClient, me: string, change: ScoreChange): boolean {
  const board = qc.getQueryData<Leaderboard>(GLOBAL_LEADERBOARD_KEY);
  if (!board) return false;
  if (change.userId === me || board.top.some((e) => e.player.id === change.userId)) return true;
  if (board.top.length < TOP_SIZE) return true;
  if (change.score >= board.top[board.top.length - 1].score) return true;
  return !!board.me && change.score >= board.me.score;
}

function friendsRelevant(qc: QueryClient, change: ScoreChange): boolean {
  const board = qc.getQueryData<FriendsLeaderboard>(FRIENDS_LEADERBOARD_KEY);
  return !!board && board.entries.some((e) => e.player.id === change.userId);
}

function flush(qc: QueryClient) {
  lastRefresh = Date.now();
  for (const board of pending) {
    void qc.invalidateQueries({ queryKey: board === "global" ? GLOBAL_LEADERBOARD_KEY : FRIENDS_LEADERBOARD_KEY });
  }
  pending.clear();
}

export function applyScoreChange(qc: QueryClient, me: string, change: ScoreChange) {
  if (globalRelevant(qc, me, change)) pending.add("global");
  if (friendsRelevant(qc, change)) pending.add("friends");
  if (pending.size === 0 || timer !== undefined) return;
  const wait = lastRefresh + REFRESH_WINDOW - Date.now();
  if (wait <= 0) {
    flush(qc);
    return;
  }
  timer = window.setTimeout(() => {
    timer = undefined;
    flush(qc);
  }, wait);
}

export function useLiveLeaderboard(): number | false {
  useEffect(() => watchTopic(LEADERBOARD_TOPIC), []);
  const open = useSyncExternalStore(onSocketChange, isSocketOpen);
  return open ? false : FALLBACK_POLL;
}
