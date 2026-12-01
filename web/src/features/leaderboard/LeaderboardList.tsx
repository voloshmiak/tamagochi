import { useTranslation } from "react-i18next";
import type { LeaderboardEntry } from "../../api/client";
import { avatarEmoji } from "../profile/avatars";

const MEDAL: Record<number, string> = { 1: "🥇", 2: "🥈", 3: "🥉" };

export function LeaderboardRow({ entry, mine }: { entry: LeaderboardEntry; mine: boolean }) {
  const { t } = useTranslation();
  return (
    <li
      aria-current={mine ? "true" : undefined}
      className={`flex items-center gap-3 rounded-xl px-3 py-2 text-sm ${mine ? "bg-mint font-bold" : entry.rank === 1 ? "bg-coral/70" : "bg-canvas"}`}
    >
      <span className="w-8 shrink-0 text-right font-extrabold">{MEDAL[entry.rank] ?? entry.rank}</span>
      <span className="min-w-0 flex-1 truncate font-bold">
        <span aria-hidden>{avatarEmoji(entry.player.avatar)}</span> {entry.player.nickname}
        {mine && <span className="ml-1 text-xs font-normal text-muted">({t("leaderboard.you")})</span>}
      </span>
      <span className="font-extrabold" aria-label={t("leaderboard.points", { n: entry.score })}>{entry.score}</span>
    </li>
  );
}

export function LeaderboardList({ entries, me, label }: { entries: LeaderboardEntry[]; me?: LeaderboardEntry; label: string }) {
  const myId = me?.player.id;
  const outside = me && !entries.some((e) => e.player.id === myId);
  return (
    <>
      <ol aria-label={label} className="flex max-h-96 flex-col gap-2 overflow-y-auto pr-1">
        {entries.map((e) => (
          <LeaderboardRow key={e.player.id} entry={e} mine={e.player.id === myId} />
        ))}
      </ol>
      {outside && (
        <ol className="flex flex-col gap-2 border-t border-lilac/50 pt-2">
          <LeaderboardRow entry={me} mine />
        </ol>
      )}
    </>
  );
}
