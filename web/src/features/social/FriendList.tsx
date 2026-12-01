import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, type Friend, type Stats } from "../../api/client";
import { errorText } from "../../api/errors";
import { avatarEmoji } from "../profile/avatars";
import { statusOf } from "../home/HomePage";
import { useBlock } from "./useBlock";

const STATS: { key: keyof Stats; icon: string }[] = [
    { key: "satiety", icon: "🍓" },
    { key: "mood", icon: "💖" },
    { key: "energy", icon: "🌙" },
    { key: "cleanliness", icon: "🫧" },
];

const STATUS_STYLE = {
    great: "bg-mint text-mint-deep",
    ok: "bg-lilac/50 text-lilac-deep",
    bad: "bg-blush text-coral-deep",
} as const;

// показник нижче цього значення підсвічуємо — як поріг push-сповіщення на сервері
const LOW = 20;

export function FriendList() {
    const { t } = useTranslation();
    const friends = useQuery({ queryKey: ["friends"], queryFn: api.friends, refetchInterval: 60_000 });
    const list = friends.data?.friends ?? [];
    const block = useBlock();

    return (
        <div className="flex flex-col gap-2">
            <h3 className="text-sm font-bold">{t("friends.my")}</h3>
            {friends.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(friends.error)}</p>}
            {friends.isSuccess && list.length === 0 && <p className="text-sm text-muted">{t("friends.none")}</p>}
            {list.length > 0 && (
                <ul className="flex flex-col gap-2">
                    {list.map((f) => (
                        <FriendRow key={f.id} friend={f} onBlock={() => block.ask(f.id, f.nickname)} blocking={block.pending} />
                    ))}
                </ul>
            )}
            {block.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(block.error)}</p>}
        </div>
    );
}

function BlockButton({ name, onClick, disabled }: { name: string; onClick: () => void; disabled: boolean }) {
    const { t } = useTranslation();
    return (
        <button
            type="button"
            disabled={disabled}
            onClick={onClick}
            aria-label={t("friends.blockName", { name })}
            title={t("friends.block")}
            className="shrink-0 rounded-full px-1.5 text-base hover:bg-blush disabled:opacity-50"
        >
            🚫
        </button>
    );
}

function FriendRow({ friend, onBlock, blocking }: { friend: Friend; onBlock: () => void; blocking: boolean }) {
    const { t } = useTranslation();
    const pet = friend.pet;

    if (!pet) {
        return (
            <li className="flex items-center gap-2 rounded-xl bg-canvas px-3 py-2 text-sm">
                <div className="min-w-0 flex-1">
                    <p className="truncate font-bold"><span aria-hidden>{avatarEmoji(friend.avatar)}</span> {friend.nickname}</p>
                    <p className="text-xs text-muted">{t("friends.noPet")}</p>
                </div>
                <BlockButton name={friend.nickname} onClick={onBlock} disabled={blocking} />
            </li>
        );
    }

    const status = statusOf(pet.stats);
    return (
        <li className="flex flex-col gap-1 rounded-xl bg-canvas px-3 py-2 text-sm">
            <div className="flex items-center gap-2">
                <span className="flex-1 truncate font-bold"><span aria-hidden>{avatarEmoji(friend.avatar)}</span> {friend.nickname}</span>
                <span className={`rounded-full px-2 py-0.5 text-xs font-bold ${STATUS_STYLE[status]}`}>{t(`pet.status.${status}`)}</span>
                <BlockButton name={friend.nickname} onClick={onBlock} disabled={blocking} />
            </div>
            <p className="text-xs text-muted">
                🐾 {pet.name} · {t(`friends.stage.${pet.stage}`)}
            </p>
            <ul className="flex flex-wrap gap-3 text-xs font-bold">
                {STATS.map(({ key, icon }) => (
                    <li key={key} className={pet.stats[key] < LOW ? "text-coral-deep" : ""}>
                        <span aria-hidden>{icon}</span>
                        <span className="sr-only">{t(`stats.${key}`)}</span> {pet.stats[key]}
                    </li>
                ))}
            </ul>
        </li>
    );
}