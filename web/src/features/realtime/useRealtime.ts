import { useEffect } from "react";
import { useQueryClient, type QueryClient } from "@tanstack/react-query";
import { api, type FriendList, type FriendPet, type Pet } from "../../api/client";
import { attachSocket, petTopic } from "./topics";
import { applyScoreChange, type ScoreChange } from "../leaderboard/live";
import { applyReplica, type Replica } from "../home/replica";

type ServerMessage = { type: string; topic?: string; data?: unknown };

const MAX_DELAY = 30_000;

// Подія з чужого каналу: оновлюємо улюбленця друга в списку друзів і у вікні перегляду (FR-SOC-04)
function applyFriendPet(qc: QueryClient, ownerId: string, pet: Pet) {
  const summary: FriendPet = { name: pet.name, appearance: pet.appearance, stage: pet.stage, stats: pet.stats };
  qc.setQueryData<FriendPet>(["friend-pet", ownerId], summary);
  qc.setQueryData<FriendList>(["friends"], (list) =>
    list ? { friends: list.friends.map((f) => (f.id === ownerId ? { ...f, pet: summary } : f)) } : list,
  );
}

export function useRealtime(userId: string | undefined) {
  const qc = useQueryClient();

  useEffect(() => {
    if (!userId) return;
    const ownTopic = petTopic(userId);

    let socket: WebSocket | null = null;
    let timer: number | undefined;
    let attempt = 0;
    let stopped = false;

    const connect = () => {
      if (stopped) return;
      const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
      socket = new WebSocket(`${protocol}//${window.location.host}/api/v1/ws`);

      socket.onopen = () => {
        attempt = 0;
        attachSocket(socket);
        // поки з'єднання не було, могли пропустити події — перечитуємо
        void qc.invalidateQueries({ queryKey: ["pet"] });
        void qc.invalidateQueries({ queryKey: ["friends"] });
        void qc.invalidateQueries({ queryKey: ["friend-pet"] });
        void qc.invalidateQueries({ queryKey: ["leaderboard"] });
      };

      socket.onmessage = (event) => {
        let msg: ServerMessage;
        try {
          msg = JSON.parse(event.data);
        } catch {
          return;
        }
        if (msg.type === "leaderboard.updated") {
          applyScoreChange(qc, userId, msg.data as ScoreChange);
          return;
        }
        const topic = msg.topic ?? ownTopic;
        if (msg.type === "pet.replica") {
          if (topic === ownTopic) applyReplica(qc, msg.data as Replica);
          return;
        }
        if (msg.type === "pet.updated") {
          if (topic === ownTopic) qc.setQueryData(["pet"], msg.data as Pet);
          else if (topic.startsWith("pet:")) applyFriendPet(qc, topic.slice(4), msg.data as Pet);
          return;
        }
        // сервер зняв підписку (дружбу розірвано або гравця заблоковано) — показуємо актуальний стан
        if (msg.type === "error") {
          const t = (msg.data as { topic?: string } | undefined)?.topic;
          if (t && t !== ownTopic) {
            void qc.invalidateQueries({ queryKey: ["friends"] });
            void qc.invalidateQueries({ queryKey: ["friend-pet", t.slice(4)] });
          }
        }
      };

      socket.onclose = () => {
        attachSocket(null);
        if (stopped) return;
        const delay = Math.min(MAX_DELAY, 1000 * 2 ** attempt);
        attempt++;
        timer = window.setTimeout(() => {
          void api.me().catch(() => undefined).finally(connect);
        }, delay);
      };
    };

    connect();

    return () => {
      stopped = true;
      window.clearTimeout(timer);
      attachSocket(null);
      socket?.close();
    };
  }, [userId, qc]);
}