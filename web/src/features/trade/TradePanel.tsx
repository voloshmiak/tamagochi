import { useTranslation } from "react-i18next";
import { Panel } from "../../components/Panel";
import { NewOfferForm } from "./NewOfferForm";

export function TradePanel() {
    const { t } = useTranslation();
    return (
        <Panel title={`🔁 ${t("trade.title")}`}>
            <NewOfferForm />
        </Panel>
    );
}
