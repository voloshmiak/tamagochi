import { useState } from "react";
import { useTranslation } from "react-i18next";
import { FriendsPanel } from "../social/FriendsPanel";
import { FriendsLeaderboard } from "../leaderboard/FriendsLeaderboard";
import { GlobalLeaderboard } from "../leaderboard/GlobalLeaderboard";
import { BerryCatch } from "./BerryCatch";
import { Hide } from "./Hide";
import { Memo } from "./Memo";

const GAMES = [
  { id: "berries", icon: "🍓", bg: "bg-coral", Game: BerryCatch },
  { id: "memo", icon: "🃏", bg: "bg-mint", Game: Memo },
  { id: "hide", icon: "🫣", bg: "bg-lilac", Game: Hide },
] as const;

export function PlayPage() {
  const { t } = useTranslation();
  const [active, setActive] = useState<string | null>(null);
  const current = GAMES.find((g) => g.id === active);

  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_320px]">
      <section className="flex flex-col gap-4">
        <h1 className="text-3xl">{t("play.title")}</h1>
        {current ? (
          <current.Game onBack={() => setActive(null)} />
        ) : (
          <ul className="grid gap-4 sm:grid-cols-3">
            {GAMES.map((g) => (
              <li key={g.id} className="card flex flex-col items-center gap-3 text-center">
                <span aria-hidden className={`grid size-20 place-items-center rounded-full text-4xl ${g.bg}`}>{g.icon}</span>
                <h2 className="text-lg">{t(`play.list.${g.id}`)}</h2>
                <p className="text-sm text-muted">{t(`play.desc.${g.id}`)}</p>
                <button onClick={() => setActive(g.id)} className="chunky bg-lilac-deep text-white [--edge:#3f2a85]">{t("play.start")}</button>
              </li>
            ))}
          </ul>
        )}
      </section>
      <aside className="flex flex-col gap-6">
        <FriendsPanel />
        <FriendsLeaderboard />
        <GlobalLeaderboard />
      </aside>
    </div>
  );
}
