import { useEffect, useState, type FormEvent } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "../../api/client";
import { errorText } from "../../api/errors";
import { avatarEmoji } from "../profile/avatars";
import { Panel } from "../../components/Panel";
import { BlockedList } from "./BlockedList";
import { FriendList } from "./FriendList";
import { IncomingRequests } from "./IncomingRequests";

export function FriendsPanel() {
    const { t } = useTranslation();
    const [query, setQuery] = useState("");
    const [submitted, setSubmitted] = useState("");
    const [sent, setSent] = useState<Record<string, boolean>>({});

    // NFR-USA-03: шукаємо під час введення (пауза 400 мс), тож «Додати друга» — це вкладка + «Додати»,
    // без окремого натискання пошуку. Кнопка 🔍 і Enter лишаються для тих, хто звик.
    useEffect(() => {
        const q = query.trim();
        if (q.length < 2 || q === submitted) return;
        const timer = window.setTimeout(() => setSubmitted(q), 400);
        return () => window.clearTimeout(timer);
    }, [query, submitted]);

    const search = useQuery({
        queryKey: ["players", submitted],
        queryFn: () => api.searchPlayers(submitted),
        enabled: submitted.length >= 2,
        retry: false,
    });

    const request = useMutation({
        mutationFn: api.sendFriendRequest,
        onSuccess: (res) => setSent((s) => ({ ...s, [res.to.id]: true })),
    });

    const onSearch = (e: FormEvent) => {
        e.preventDefault();
        request.reset();
        setSubmitted(query.trim());
    };

    const players = search.data?.players ?? [];

    return (
        <Panel title={`👥 ${t("friends.title")}`}>
            <IncomingRequests />
            <FriendList />
            <BlockedList />
            <hr className="border-lilac/50" />
            <h3 className="text-sm font-bold">{t("friends.find")}</h3>
            <form onSubmit={onSearch} className="flex gap-2">
                <input
                    className="field"
                    aria-label={t("friends.search")}
                    placeholder={t("friends.searchPlaceholder")}
                    value={query}
                    minLength={2}
                    maxLength={20}
                    required
                    onChange={(e) => {
                        request.reset();
                        setQuery(e.target.value);
                    }}
                />
                <button type="submit" aria-label={t("friends.search")} className="chunky shrink-0 bg-lilac [--edge:#6a48c9]">
                    🔍
                </button>
            </form>

            {search.isFetching && <p className="text-sm text-muted">{t("friends.searching")}</p>}
            {search.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(search.error)}</p>}
            {search.isSuccess && players.length === 0 && <p className="text-sm text-muted">{t("friends.nobody")}</p>}

            {players.length > 0 && (
                <ul className="flex flex-col gap-2">
                    {players.map((p) => (
                        <li key={p.id} className="flex items-center gap-3 rounded-xl bg-canvas px-3 py-2 text-sm">
                            <span className="flex-1 truncate font-bold"><span aria-hidden>{avatarEmoji(p.avatar)}</span> {p.nickname}</span>
                            {sent[p.id] ? (
                                <span className="text-xs font-bold text-mint-deep">✓ {t("friends.sent")}</span>
                            ) : (
                                <button
                                    type="button"
                                    disabled={request.isPending}
                                    onClick={() => request.mutate(p.nickname)}
                                    className="chunky bg-mint px-3 py-1.5 text-xs [--edge:#23804a]"
                                >
                                    {t("friends.add")}
                                </button>
                            )}
                        </li>
                    ))}
                </ul>
            )}

            {request.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(request.error)}</p>}
        </Panel>
    );
}