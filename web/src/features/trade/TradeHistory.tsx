import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, type TradeOffer } from "../../api/client";
import { OfferItems } from "./OfferItems";

const STATUS_STYLE: Record<TradeOffer["status"], string> = {
    pending: "bg-canvas",
    completed: "bg-mint/40",
    failed: "bg-blush/60",
    declined: "bg-canvas",
    cancelled: "bg-canvas",
    expired: "bg-canvas",
};

export function TradeHistory() {
    const { t, i18n } = useTranslation();
    const me = useQuery({ queryKey: ["me"], queryFn: api.me, retry: false });
    const history = useQuery({ queryKey: ["trades", "history"], queryFn: api.tradeHistory });
    const list = history.data?.offers ?? [];
    const name = (n: string) => n || t("trade.unknownPlayer");
    const date = (iso?: string) => (iso ? new Date(iso).toLocaleString(i18n.language, { dateStyle: "short", timeStyle: "short" }) : "");

    return (
        <details className="flex flex-col gap-2">
            <summary className="cursor-pointer text-sm font-bold">{t("trade.history")}</summary>
            {history.isSuccess && list.length === 0 && <p className="mt-2 text-sm text-muted">{t("trade.noHistory")}</p>}
            {list.length > 0 && (
                <ul className="mt-2 flex flex-col gap-2">
                    {list.map((o) => {
                        const sent = o.from.id === me.data?.id;
                        const other = name(sent ? o.to.nickname : o.from.nickname);
                        return (
                            <li key={o.id} className={`flex flex-col gap-1 rounded-xl px-3 py-2 text-sm ${STATUS_STYLE[o.status]}`}>
                                <div className="flex items-center justify-between gap-2">
                                    <span className="truncate font-bold">{sent ? t("trade.to", { name: other }) : t("trade.from", { name: other })}</span>
                                    <span className="shrink-0 text-xs font-bold">{t(`trade.status.${o.status}`)}</span>
                                </div>
                                <div>{name(o.from.nickname)} {t("trade.gives")}: <OfferItems items={o.give} /></div>
                                <div>{name(o.from.nickname)} {t("trade.asks")}: <OfferItems items={o.want} /></div>
                                {o.failReason && <div className="text-xs text-coral-deep">{t(`trade.failReason.${o.failReason}`)}</div>}
                                <div className="text-xs text-muted">{date(o.closedAt ?? o.createdAt)}</div>
                            </li>
                        );
                    })}
                </ul>
            )}
        </details>
    );
}
