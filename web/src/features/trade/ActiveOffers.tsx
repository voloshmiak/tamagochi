import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, type TradeOffer } from "../../api/client";
import { errorText } from "../../api/errors";
import { OfferItems } from "./OfferItems";

type Answer = { offerId: string; kind: "accept" | "decline" | "cancel" };

const acceptKeys = new Map<string, string>();

function acceptKey(offerId: string): string {
    let key = acceptKeys.get(offerId);
    if (!key) {
        key = crypto.randomUUID();
        acceptKeys.set(offerId, key);
    }
    return key;
}

const ANSWERS = {
    accept: (offerId: string) => api.acceptTrade(offerId, acceptKey(offerId)),
    decline: api.declineTrade,
    cancel: api.cancelTrade,
};

export function ActiveOffers() {
    const { t, i18n } = useTranslation();
    const qc = useQueryClient();
    const me = useQuery({ queryKey: ["me"], queryFn: api.me, retry: false });
    const offers = useQuery({ queryKey: ["trades", "active"], queryFn: api.activeTrades, refetchInterval: 30_000 });

    const answer = useMutation({
        mutationFn: ({ offerId, kind }: Answer) => ANSWERS[kind](offerId),
        onSettled: () => {
            void qc.invalidateQueries({ queryKey: ["trades"] });
            void qc.invalidateQueries({ queryKey: ["inventory"] });
        },
    });

    const list = offers.data?.offers ?? [];
    const name = (n: string) => n || t("trade.unknownPlayer");
    const time = (iso: string) => new Date(iso).toLocaleString(i18n.language, { dateStyle: "short", timeStyle: "short" });

    const row = (o: TradeOffer) => {
        const incoming = o.to.id === me.data?.id;
        const other = name(incoming ? o.from.nickname : o.to.nickname);
        return (
            <li key={o.id} className={`flex flex-col gap-1.5 rounded-xl px-3 py-2 text-sm ${incoming ? "bg-blush/60" : "bg-canvas"}`}>
                <div className="flex items-center justify-between gap-2">
                    <span className="truncate font-bold">{incoming ? t("trade.from", { name: other }) : t("trade.to", { name: other })}</span>
                    <span className="shrink-0 text-xs text-muted">{t("trade.expiresAt", { time: time(o.expiresAt) })}</span>
                </div>
                <div>{name(o.from.nickname)} {t("trade.gives")}: <OfferItems items={o.give} /></div>
                <div>{name(o.from.nickname)} {t("trade.asks")}: <OfferItems items={o.want} /></div>
                <div className="flex justify-end gap-2">
                    {incoming ? (
                        <>
                            <button
                                type="button"
                                disabled={answer.isPending}
                                onClick={() => answer.mutate({ offerId: o.id, kind: "accept" })}
                                aria-label={t("trade.acceptFrom", { name: other })}
                                className="chunky bg-mint px-3 py-1.5 text-xs [--edge:#23804a]"
                            >
                                ✓ {t("trade.accept")}
                            </button>
                            <button
                                type="button"
                                disabled={answer.isPending}
                                onClick={() => answer.mutate({ offerId: o.id, kind: "decline" })}
                                aria-label={t("trade.declineFrom", { name: other })}
                                className="chunky bg-white px-3 py-1.5 text-xs [--edge:#c4573a]"
                            >
                                ✕
                            </button>
                        </>
                    ) : (
                        <button
                            type="button"
                            disabled={answer.isPending}
                            onClick={() => answer.mutate({ offerId: o.id, kind: "cancel" })}
                            aria-label={t("trade.cancelTo", { name: other })}
                            className="chunky bg-white px-3 py-1.5 text-xs [--edge:#c4573a]"
                        >
                            {t("trade.cancel")}
                        </button>
                    )}
                </div>
            </li>
        );
    };

    return (
        <div className="flex flex-col gap-2">
            <h3 className="flex items-center gap-2 text-sm font-bold">
                {t("trade.active")}
                {list.length > 0 && <span className="rounded-full bg-coral px-2 text-xs">{list.length}</span>}
            </h3>
            {offers.isSuccess && list.length === 0 && <p className="text-sm text-muted">{t("trade.noActive")}</p>}
            {list.length > 0 && <ul className="flex flex-col gap-2">{list.map(row)}</ul>}
            {answer.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(answer.error)}</p>}
        </div>
    );
}
