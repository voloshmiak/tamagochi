import { useTranslation } from "react-i18next";
import { useOnline } from "../features/offline/offline";

export function OfflineBanner() {
  const { t } = useTranslation();
  const online = useOnline();

  if (online) return null;

  return (
    <div role="status" className="bg-lilac-deep px-4 py-2 text-center text-sm font-bold text-white">
      📴 {t("offline.banner")}
    </div>
  );
}