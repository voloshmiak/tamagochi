import { useEffect } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { api, type Pet } from "../../api/client";

type ServerMessage = { type: string; data?: unknown };

const MAX_DELAY = 30_000;

export function useRealtime(enabled: boolean) {
    const qc = useQueryClient();

    useEffect(() => {
        if (!enabled) return;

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
                void qc.invalidateQueries({ queryKey: ["pet"] });
            };

            socket.onmessage = (event) => {
                let msg: ServerMessage;
                try {
                    msg = JSON.parse(event.data);
                } catch {
                    return;
                }
                if (msg.type === "pet.updated") qc.setQueryData(["pet"], msg.data as Pet);
            };

            socket.onclose = () => {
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
            socket?.close();
        };
    }, [enabled, qc]);
}