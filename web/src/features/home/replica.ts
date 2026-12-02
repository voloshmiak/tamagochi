import { useEffect, useState } from "react";
import { useQuery, type QueryClient } from "@tanstack/react-query";

export type Replica = { text: string; source: "llm" | "cache" | "template"; event: string; emotion: string; behavior: string };

type Shown = Replica & { at: number };

const SHOW_MS = 10_000;
const KEY = ["replica"] as const;

export function applyReplica(qc: QueryClient, replica: Replica) {
  qc.setQueryData<Shown>(KEY, { ...replica, at: Date.now() });
}

export function useReplica(): Replica | undefined {
  const { data } = useQuery<Shown | null>({ queryKey: KEY, queryFn: () => null, enabled: false, staleTime: Infinity });
  const [now, setNow] = useState(() => Date.now());
  const left = data ? data.at + SHOW_MS - now : 0;
  useEffect(() => {
    if (left <= 0) return;
    const timer = window.setTimeout(() => setNow(Date.now()), left);
    return () => window.clearTimeout(timer);
  }, [left, data]);
  useEffect(() => setNow(Date.now()), [data]);
  return data && data.at + SHOW_MS > now ? data : undefined;
}
