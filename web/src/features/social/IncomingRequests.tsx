import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "../../api/client";
import { errorText } from "../../api/errors";
import { avatarEmoji } from "../profile/avatars";
import { useBlock } from "./useBlock";

type Answer = { userId: string; accept: boolean };

export function IncomingRequests() {
    const { t } = useTranslation();
    const qc = useQueryClient();
    const requests = useQuery({ queryKey: ["friend-requests"], queryFn: api.friendRequests, refetchInterval: 60_000 });

    const answer = useMutation({
        mutationFn: ({ userId, accept }: Answer) => (accept ? api.acceptFriendRequest(userId) : api.declineFriendRequest(userId)),
        // і після успіху, і після помилки (запит міг уже зникнути) — перечитуємо списки
        onSettled: () => {
            void qc.invalidateQueries({ queryKey: ["friend-requests"] });
            void qc.invalidateQueries({ queryKey: ["friends"] });
            void qc.invalidateQueries({ queryKey: ["leaderboard"] });
        },
    });

    const block = useBlock();
    const list = requests.data?.requests ?? [];
    if (list.length === 0 && !answer.error && !block.error) return null;

    return (
        <>
            <div className="flex flex-col gap-2">
                <h3 className="flex items-center gap-2 text-sm font-bold">
                    {t("friends.requests")}
                    {list.length > 0 && <span className="rounded-full bg-coral px-2 text-xs">{list.length}</span>}
                </h3>
                <ul className="flex flex-col gap-2">
                    {list.map((r) => (
                        <li key={r.from.id} className="flex items-center gap-2 rounded-xl bg-blush/60 px-3 py-2 text-sm">
                            <span className="flex-1 truncate font-bold"><span aria-hidden>{avatarEmoji(r.from.avatar)}</span> {r.from.nickname}</span>
                            <button
                                type="button"
                                disabled={answer.isPending}
                                onClick={() => answer.mutate({ userId: r.from.id, accept: true })}
                                aria-label={t("friends.acceptFrom", { name: r.from.nickname })}
                                className="chunky bg-mint px-3 py-1.5 text-xs [--edge:#23804a]"
                            >
                                ✓ {t("friends.accept")}
                            </button>
                            <button
                                type="button"
                                disabled={answer.isPending}
                                onClick={() => answer.mutate({ userId: r.from.id, accept: false })}
                                aria-label={t("friends.declineFrom", { name: r.from.nickname })}
                                className="chunky bg-white px-3 py-1.5 text-xs [--edge:#c4573a]"
                            >
                                ✕
                            </button>
                            <button
                                type="button"
                                disabled={block.pending}
                                onClick={() => block.ask(r.from.id, r.from.nickname)}
                                aria-label={t("friends.blockName", { name: r.from.nickname })}
                                title={t("friends.block")}
                                className="shrink-0 rounded-full px-1.5 text-base hover:bg-blush disabled:opacity-50"
                            >
                                🚫
                            </button>
                        </li>
                    ))}
                </ul>
                {answer.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(answer.error)}</p>}
                {block.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(block.error)}</p>}
            </div>
            <hr className="border-lilac/50" />
        </>
    );
}