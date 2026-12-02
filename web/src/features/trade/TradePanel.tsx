import { useTranslation } from "react-i18next";
import { Panel } from "../../components/Panel";
import { ActiveOffers } from "./ActiveOffers";
import { NewOfferForm } from "./NewOfferForm";
import { TradeHistory } from "./TradeHistory";

export function TradePanel() {
    const { t } = useTranslation();
    return (
        <Panel title={`🔁 ${t("trade.title")}`}>
            <ActiveOffers />
            <hr className="border-lilac/50" />
            <NewOfferForm />
            <hr className="border-lilac/50" />
            <TradeHistory />
        </Panel>
    );
}
