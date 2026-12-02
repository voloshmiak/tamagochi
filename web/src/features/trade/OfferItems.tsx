import { useTranslation } from "react-i18next";
import { ITEM_EMOJI } from "../home/demo";

export function OfferItems({ items }: { items: Record<string, number> }) {
    const { t } = useTranslation();
    const entries = Object.entries(items);
    if (entries.length === 0) return <span className="text-muted">{t("trade.nothing")}</span>;
    return (
        <span className="inline-flex flex-wrap gap-1.5">
            {entries.map(([id, n]) => (
                <span key={id} title={t(`backpack.items.${id}`, { defaultValue: id })}>
                    <span aria-hidden>{ITEM_EMOJI[id] ?? "🎁"}</span>
                    <span className="sr-only">{t(`backpack.items.${id}`, { defaultValue: id })}</span>×{n}
                </span>
            ))}
        </span>
    );
}
