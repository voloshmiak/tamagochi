import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "../../api/client";
import { errorText } from "../../api/errors";
import { Panel } from "../../components/Panel";
import { LeaderboardList } from "./LeaderboardList";
import { GLOBAL_LEADERBOARD_KEY, useLiveLeaderboard } from "./live";

export function GlobalLeaderboard() {
  const { t } = useTranslation();
  const refetchInterval = useLiveLeaderboard();
  const board = useQuery({ queryKey: GLOBAL_LEADERBOARD_KEY, queryFn: api.globalLeaderboard, refetchInterval });
  const top = board.data?.top ?? [];
  const me = board.data?.me;

  return (
    <Panel title={`🌍 ${t("leaderboard.global")}`}>
      {board.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(board.error)}</p>}
      {board.isSuccess && top.length === 0 && <p className="text-sm text-muted">{t("leaderboard.empty")}</p>}
      {top.length > 0 && <LeaderboardList entries={top} me={me} label={t("leaderboard.global")} />}
      {board.isSuccess && !me && top.length > 0 && <p className="text-xs text-muted">{t("leaderboard.unranked")}</p>}
      {me && <p className="text-xs text-muted">{t("leaderboard.myPlace", { rank: me.rank, score: me.score })}</p>}
    </Panel>
  );
}
