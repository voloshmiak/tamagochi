// Підписки на канали WebSocket (FR-SOC-04). Компоненти кажуть, чиїх улюбленців показують
// (watchTopic), а useRealtime тримає з'єднання і після перепідключення підписується знову.
// Лічильник потрібен, бо на одного друга можуть дивитися і список друзів, і вікно перегляду.

const watched = new Map<string, number>();
let socket: WebSocket | null = null;
const socketListeners = new Set<() => void>();

export function isSocketOpen(): boolean {
  return socket?.readyState === WebSocket.OPEN;
}

export function onSocketChange(listener: () => void): () => void {
  socketListeners.add(listener);
  return () => {
    socketListeners.delete(listener);
  };
}

function send(type: "subscribe" | "unsubscribe", topic: string) {
  if (socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ type, topic }));
}

export const petTopic = (ownerId: string) => `pet:${ownerId}`;

/** Підписатися на канал; повертає функцію відписки. */
export function watchTopic(topic: string): () => void {
  const n = watched.get(topic) ?? 0;
  watched.set(topic, n + 1);
  if (n === 0) send("subscribe", topic);
  return () => {
    const left = (watched.get(topic) ?? 1) - 1;
    if (left > 0) {
      watched.set(topic, left);
      return;
    }
    watched.delete(topic);
    send("unsubscribe", topic);
  };
}

/** Викликає useRealtime, коли з'єднання відкрилося: відновлюємо всі підписки. */
export function attachSocket(ws: WebSocket | null) {
  socket = ws;
  if (ws?.readyState === WebSocket.OPEN) {
    for (const topic of watched.keys()) send("subscribe", topic);
  }
  socketListeners.forEach((listener) => listener());
}