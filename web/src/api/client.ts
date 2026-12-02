import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export type Pet = components["schemas"]["Pet"];
export type User = components["schemas"]["User"];
export type Action = components["schemas"]["Action"];
export type Reaction = components["schemas"]["Reaction"];
export type Stats = Pet["stats"];
export type AuthProvider = components["schemas"]["AuthProvider"];
export type NotificationKind = components["schemas"]["NotificationKind"];
export type NotificationPreferences = components["schemas"]["NotificationPreferences"];
export type PushSubscriptionBody = components["schemas"]["PushSubscription"];
export type Player = components["schemas"]["Player"];
export type Avatar = components["schemas"]["Avatar"];
export type UpdateProfile = components["schemas"]["UpdateProfileRequest"];
export type Friend = components["schemas"]["Friend"];
export type FriendPet = components["schemas"]["FriendPet"];
export type FriendList = components["schemas"]["FriendList"];
export type Leaderboard = components["schemas"]["Leaderboard"];
export type LeaderboardEntry = components["schemas"]["LeaderboardEntry"];
export type FriendsLeaderboard = components["schemas"]["FriendsLeaderboard"];
export type TradeOffer = components["schemas"]["TradeOffer"];
export type NewTradeOffer = components["schemas"]["NewTradeOffer"];

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly retryAfter = 0,
  ) {
    super(message);
  }
}

const AUTH_PATHS = ["/auth/login", "/auth/register", "/auth/refresh", "/auth/logout"];

let inflightRefresh: Promise<boolean> | null = null;

function refreshSession(): Promise<boolean> {
  if (!inflightRefresh) {
    inflightRefresh = fetch("/api/v1/auth/refresh", { method: "POST", credentials: "include" })
        .then((res) => res.ok)
        .catch(() => false)
        .finally(() => {
          inflightRefresh = null;
        });
  }
  return inflightRefresh;
}

async function fetchWithRefresh(input: Request): Promise<Response> {
  const retry = input.clone();
  const res = await fetch(input);
  const { pathname } = new URL(input.url);
  if (res.status !== 401 || AUTH_PATHS.some((p) => pathname.endsWith(p))) return res;
  return (await refreshSession()) ? fetch(retry) : res;
}

const http = createClient<paths>({ baseUrl: "/api/v1", credentials: "include", fetch: fetchWithRefresh });

async function unwrap<T>(req: Promise<{ data?: T; error?: unknown; response: Response }>): Promise<T> {
  const { data, error, response } = await req;
  if (!response.ok) {
    const e = (error ?? {}) as { error?: string; message?: string };
    const retryAfter = Number(response.headers.get("Retry-After") ?? 0) || 0;
    throw new ApiError(response.status, e.error ?? "unknown", e.message ?? response.statusText, retryAfter);
  }
  return data as T;
}

const nullOn = (status: number) => (err: unknown) => {
  if (err instanceof ApiError && err.status === status) return null;
  throw err;
};

export const api = {
  register: (email: string, password: string, nickname: string) =>
    unwrap(http.POST("/auth/register", { body: { email, password, nickname } })),
  login: (email: string, password: string) => unwrap(http.POST("/auth/login", { body: { email, password } })),
  forgotPassword: (email: string) => unwrap(http.POST("/auth/password/forgot", { body: { email } })),
  resetPassword: (token: string, password: string) =>
    unwrap(http.POST("/auth/password/reset", { body: { token, password } })),
  logout: () => unwrap(http.POST("/auth/logout")),
  me: () => unwrap(http.GET("/me")).catch(nullOn(401)),
  updateMe: (body: UpdateProfile) => unwrap(http.PATCH("/me", { body })),
  deleteMe: (nickname: string) => unwrap(http.DELETE("/me", { body: { nickname } })),
  myPet: () => unwrap(http.GET("/pets/me")).catch(nullOn(404)),
  createPet: (name: string, appearance: string) => unwrap(http.POST("/pets", { body: { name, appearance } })),
  act: (action: Action) => unwrap(http.POST("/pets/me/actions", { body: { action } })),
  inventory: () => unwrap(http.GET("/inventory")),
  claimDailyReward: () => unwrap(http.POST("/inventory/daily-reward")),
  authProviders: () => unwrap(http.GET("/auth/providers")),
  pushKey: () => unwrap(http.GET("/notifications/push-key")),
  subscribePush: (body: PushSubscriptionBody) => unwrap(http.POST("/notifications/subscriptions", { body })),
  unsubscribePush: (endpoint: string) => unwrap(http.DELETE("/notifications/subscriptions", { body: { endpoint } })),
  notificationPreferences: () => unwrap(http.GET("/notifications/preferences")),
  setNotificationPreferences: (body: NotificationPreferences) => unwrap(http.PUT("/notifications/preferences", { body })),
  searchPlayers: (nickname: string) => unwrap(http.GET("/players", { params: { query: { nickname } } })),
  sendFriendRequest: (nickname: string) => unwrap(http.POST("/friends/requests", { body: { nickname } })),
  friends: () => unwrap(http.GET("/friends")),
  friendRequests: () => unwrap(http.GET("/friends/requests")),
  acceptFriendRequest: (userId: string) =>
      unwrap(http.POST("/friends/requests/{userId}/accept", { params: { path: { userId } } })),
  declineFriendRequest: (userId: string) =>
      unwrap(http.POST("/friends/requests/{userId}/decline", { params: { path: { userId } } })),
  playerPet: (userId: string) => unwrap(http.GET("/players/{userId}/pet", { params: { path: { userId } } })),
  blockedPlayers: () => unwrap(http.GET("/players/blocked")),
  blockPlayer: (userId: string) => unwrap(http.PUT("/players/{userId}/block", { params: { path: { userId } } })),
  unblockPlayer: (userId: string) => unwrap(http.DELETE("/players/{userId}/block", { params: { path: { userId } } })),
  globalLeaderboard: () => unwrap(http.GET("/leaderboard/global")),
  friendsLeaderboard: () => unwrap(http.GET("/leaderboard/friends")),
  createTrade: (body: NewTradeOffer) => unwrap(http.POST("/trades", { body })),
  activeTrades: () => unwrap(http.GET("/trades")),
  tradeHistory: () => unwrap(http.GET("/trades/history")),
  acceptTrade: (offerId: string, idempotencyKey: string) =>
    unwrap(http.POST("/trades/{offerId}/accept", { params: { path: { offerId }, header: { "Idempotency-Key": idempotencyKey } } })),
  declineTrade: (offerId: string) => unwrap(http.POST("/trades/{offerId}/decline", { params: { path: { offerId } } })),
  cancelTrade: (offerId: string) => unwrap(http.POST("/trades/{offerId}/cancel", { params: { path: { offerId } } })),
};

export const oauthStartURL = (provider: AuthProvider) => `/api/v1/auth/oauth/${provider}`;