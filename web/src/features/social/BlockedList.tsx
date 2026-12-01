import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "../../api/client";
import { errorText } from "../../api/errors";
import { avatarEmoji } from "../profile/avatars";

// Заблоковані гравці з кнопкою «Розблокувати» (FR-SOC-05). Порожній список не показуємо.
export function BlockedList() {
    const { t } = useTranslation();
    const qc = useQueryClient();
    const blocked = useQuery({ queryKey: ["blocked"], queryFn: api.blockedPlayers });
    const unblock = useMutation({
        mutationFn: api.unblockPlayer,
        onSettled: () => void qc.invalidateQueries({ queryKey: ["blocked"] }),
    });

    const list = blocked.data?.players ?? [];
    if (list.length === 0) return null;

    return (
        <details className="rounded-xl bg-canvas px-3 py-2 text-sm">
            <summary className="cursor-pointer font-bold">
                🚫 {t("friends.blocked")} ({list.length})
            </summary>
            <ul className="mt-2 flex flex-col gap-2">
                {list.map((p) => (
                    <li key={p.id} className="flex items-center gap-2">
                        <span className="flex-1 truncate"><span aria-hidden>{avatarEmoji(p.avatar)}</span> {p.nickname}</span>
                        <button
                            type="button"
                            disabled={unblock.isPending}
                            onClick={() => unblock.mutate(p.id)}
                            aria-label={t("friends.unblockName", { name: p.nickname })}
                            className="chunky bg-white px-3 py-1 text-xs [--edge:rgba(0,0,0,.15)]"
                        >
                            {t("friends.unblock")}
                        </button>
                    </li>
                ))}
            </ul>
            <p className="mt-2 text-xs text-muted">{t("friends.unblockHint")}</p>
            {unblock.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(unblock.error)}</p>}
        </details>
    );
}