import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "../../api/client";

/** Блокування гравця з підтвердженням (FR-SOC-05). Після нього оновлюються друзі, запити й список заблокованих. */
export function useBlock() {
    const { t } = useTranslation();
    const qc = useQueryClient();
    const block = useMutation({
        mutationFn: api.blockPlayer,
        onSettled: () => {
            void qc.invalidateQueries({ queryKey: ["friends"] });
            void qc.invalidateQueries({ queryKey: ["leaderboard"] });
            void qc.invalidateQueries({ queryKey: ["friend-requests"] });
            void qc.invalidateQueries({ queryKey: ["blocked"] });
        },
    });
    const ask = (userId: string, nickname: string) => {
        if (window.confirm(t("friends.blockConfirm", { name: nickname }))) block.mutate(userId);
    };
    return { ask, pending: block.isPending, error: block.error };
}