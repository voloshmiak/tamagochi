import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "../../api/client";
import { errorText } from "../../api/errors";
import { ITEM_EMOJI } from "../home/demo";

export const TRADE_ITEMS = ["apple", "fish", "ball", "soap"] as const;

type Counts = Record<string, number>;

function positive(counts: Counts): Counts {
    return Object.fromEntries(Object.entries(counts).filter(([, n]) => n > 0));
}

export function NewOfferForm() {
    const { t } = useTranslation();
    const qc = useQueryClient();
    const friends = useQuery({ queryKey: ["friends"], queryFn: api.friends });
    const [toUserId, setToUserId] = useState("");
    const [give, setGive] = useState<Counts>({});
    const [want, setWant] = useState<Counts>({});

    const create = useMutation({
        mutationFn: api.createTrade,
        onSuccess: () => {
            setGive({});
            setWant({});
            void qc.invalidateQueries({ queryKey: ["trades"] });
            void qc.invalidateQueries({ queryKey: ["inventory"] });
        },
    });

    const list = friends.data?.friends ?? [];
    if (friends.isSuccess && list.length === 0) return <p className="text-sm text-muted">{t("trade.noFriends")}</p>;

    const onSubmit = (e: FormEvent) => {
        e.preventDefault();
        create.mutate({ toUserId, give: positive(give), want: positive(want) });
    };

    const counter = (side: "give" | "want", counts: Counts, set: (c: Counts) => void) => (
        <fieldset className="flex flex-col gap-1">
            <legend className="text-xs font-bold">{t(`trade.${side}`)}</legend>
            <div className="grid grid-cols-4 gap-2">
                {TRADE_ITEMS.map((id) => (
                    <label key={id} className="flex flex-col items-center gap-1 rounded-xl bg-canvas p-1 text-xl">
                        <span aria-hidden>{ITEM_EMOJI[id]}</span>
                        <span className="sr-only">{`${t(`trade.${side}`)}: ${t(`backpack.items.${id}`)}`}</span>
                        <input
                            type="number"
                            min={0}
                            max={99}
                            inputMode="numeric"
                            className="w-full rounded-lg bg-white px-1 text-center text-sm"
                            value={counts[id] ?? 0}
                            onChange={(e) => {
                                create.reset();
                                set({ ...counts, [id]: Math.max(0, Number(e.target.value) || 0) });
                            }}
                        />
                    </label>
                ))}
            </div>
        </fieldset>
    );

    return (
        <form onSubmit={onSubmit} className="flex flex-col gap-3">
            <h3 className="text-sm font-bold">{t("trade.new")}</h3>
            <label className="flex flex-col gap-1 text-xs font-bold">
                {t("trade.friend")}
                <select className="field" required value={toUserId} onChange={(e) => setToUserId(e.target.value)}>
                    <option value="" disabled>{t("trade.chooseFriend")}</option>
                    {list.map((f) => (
                        <option key={f.id} value={f.id}>{f.nickname}</option>
                    ))}
                </select>
            </label>
            {counter("give", give, setGive)}
            <p className="text-xs text-muted">{t("trade.reservedHint")}</p>
            {counter("want", want, setWant)}
            <button type="submit" disabled={create.isPending || !toUserId} className="chunky bg-mint [--edge:#23804a]">
                {t("trade.send")}
            </button>
            {create.isSuccess && <p role="status" className="text-sm font-bold text-mint-deep">{t("trade.sent")}</p>}
            {create.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(create.error)}</p>}
        </form>
    );
}
