import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, type Friend, type Stats } from "../../api/client";
import { errorText } from "../../api/errors";
import { PetFigure } from "../../components/PetFigure";
import { feelingOf } from "../home/HomePage";
import { avatarEmoji } from "../profile/avatars";
import { petTopic, watchTopic } from "../realtime/topics";

const BARS: { key: keyof Stats; icon: string; bar: string }[] = [
  { key: "satiety", icon: "🍓", bar: "bg-coral" },
  { key: "energy", icon: "🌙", bar: "bg-lilac-deep" },
  { key: "mood", icon: "💖", bar: "bg-pink" },
  { key: "cleanliness", icon: "🫧", bar: "bg-mint-deep" },
];

// FR-SOC-04: улюбленець друга в реальному часі. Початковий стан — GET /players/{id}/pet
// (сервер віддає його лише другові), далі — події pet.updated з каналу pet:{id} через WebSocket.
export function FriendPetView({ friend, onClose }: { friend: Friend; onClose: () => void }) {
  const { t } = useTranslation();
  const closeRef = useRef<HTMLButtonElement>(null);
  const pet = useQuery({ queryKey: ["friend-pet", friend.id], queryFn: () => api.playerPet(friend.id), retry: false });
  const [flash, setFlash] = useState(false);
  const first = useRef(true);

  useEffect(() => watchTopic(petTopic(friend.id)), [friend.id]);

  // коротка підсвітка, коли стан змінився — видно, що оновлення прийшло наживо
  useEffect(() => {
    if (!pet.data) return;
    if (first.current) {
      first.current = false;
      return;
    }
    setFlash(true);
    const timer = window.setTimeout(() => setFlash(false), 1200);
    return () => window.clearTimeout(timer);
  }, [pet.data]);

  useEffect(() => {
    closeRef.current?.focus();
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    <div className="fixed inset-0 z-50 grid place-items-center bg-ink/40 p-4" onClick={onClose}>
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="friend-pet-title"
        className="card flex w-full max-w-sm flex-col items-center gap-3"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex w-full items-center gap-2">
          <h2 id="friend-pet-title" className="flex-1 truncate text-xl">
            <span aria-hidden>{avatarEmoji(friend.avatar)}</span> {friend.nickname}
          </h2>
          <span className="flex items-center gap-1 text-xs font-bold text-mint-deep">
            <span aria-hidden className="inline-block size-2 rounded-full bg-mint-deep" /> {t("friends.live")}
          </span>
          <button ref={closeRef} type="button" onClick={onClose} aria-label={t("friends.close")} className="rounded-full px-2 text-lg hover:bg-blush">
            ✕
          </button>
        </div>

        {pet.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(pet.error)}</p>}
        {pet.data && (
          <>
            <div className={`rounded-3xl px-6 py-2 transition-colors ${flash ? "bg-mint" : "bg-canvas"}`}>
              <PetFigure feeling={feelingOf(pet.data.stats)} label={pet.data.name} />
            </div>
            <p className="text-sm font-bold">
              🐾 {pet.data.name} · {t(`friends.stage.${pet.data.stage}`)}
            </p>
            <ul className="flex w-full flex-col gap-2" aria-live="polite">
              {BARS.map(({ key, icon, bar }) => (
                <li key={key}>
                  <div className="mb-1 flex justify-between text-sm font-bold">
                    <span>
                      <span aria-hidden>{icon}</span> {t(`stats.${key}`)}
                    </span>
                    <span>{pet.data.stats[key]}%</span>
                  </div>
                  <div
                    role="progressbar"
                    aria-label={t(`stats.${key}`)}
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-valuenow={pet.data.stats[key]}
                    className="h-3 overflow-hidden rounded-full bg-lilac/40"
                  >
                    <div className={`h-full rounded-full transition-[width] duration-500 ${bar}`} style={{ width: `${pet.data.stats[key]}%` }} />
                  </div>
                </li>
              ))}
            </ul>
            <p className="text-xs text-muted">{t("friends.liveHint")}</p>
          </>
        )}
      </div>
    </div>
  );
}