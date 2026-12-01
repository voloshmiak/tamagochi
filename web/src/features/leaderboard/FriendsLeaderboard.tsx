import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api } from "../../api/client";
import { errorText } from "../../api/errors";
import { Panel } from "../../components/Panel";
import { LeaderboardList } from "./LeaderboardList";

export const FRIENDS_LEADERBOARD_KEY = ["leaderboard", "friends"] as const;

export function FriendsLeaderboard() {
  const { t } = useTranslation();
  const board = useQuery({ queryKey: FRIENDS_LEADERBOARD_KEY, queryFn: api.friendsLeaderboard });
  const entries = board.data?.entries ?? [];

  return (
    <Panel title={`🏆 ${t("play.friends")}`}>
      {board.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(board.error)}</p>}
      {entries.length > 0 && <LeaderboardList entries={entries} me={board.data?.me} label={t("play.friends")} />}
      {board.isSuccess && entries.length <= 1 && <p className="text-xs text-muted">{t("leaderboard.noFriends")}</p>}
    </Panel>
  );
}
