import i18n from "../i18n";
import { ApiError } from "./client";

export function errorText(err: unknown): string {
  const t = i18n.t;
  if (!(err instanceof ApiError)) return t("errors.network");

  const msg = err.message.toLowerCase();
  const minutes = Math.max(1, Math.ceil(err.retryAfter / 60));

  switch (err.code) {
    case "offline":
      return t("errors.network");
    case "rate_limited":
      return t("auth.tooMany", { minutes });
    case "cooldown":
      return err.retryAfter < 60 ? t("errors.waitSeconds", { s: err.retryAfter }) : t("errors.waitMinutes", { minutes });
    case "unauthorized":
      return msg.includes("invalid email or password") ? t("errors.invalidCredentials") : t("errors.sessionExpired");
    case "forbidden":
      if (msg.includes("trade with friends")) return t("errors.notFriends");
      if (msg.includes("only the recipient") || msg.includes("only the initiator")) return t("errors.notYourOffer");
      return msg.includes("only friends") ? t("errors.petPrivate") : t("errors.forbidden");
    case "not_found":
      if (msg.includes("not blocked")) return t("errors.notFound");
      if (msg.includes("friend request")) return t("errors.requestGone");
      if (msg.includes("trade offer")) return t("errors.tradeClosed");
      return msg.includes("player") || msg.includes("user") ? t("errors.playerNotFound") : t("errors.notFound");
    case "conflict":
      if (msg.includes("email already")) return t("errors.emailTaken");
      if (msg.includes("nickname already")) return t("errors.nicknameTaken");
      if (msg.includes("already has a pet")) return t("errors.petExists");
      if (msg.includes("offer has expired")) return t("errors.tradeExpired");
      if (msg.includes("offer is already closed")) return t("errors.tradeClosed");
      if (msg.includes("not enough items")) return t("errors.notEnoughItems");
      if (msg.includes("no item")) return t("errors.noItem");
      if (msg.includes("already sent you")) return t("errors.incomingRequest");
      if (msg.includes("request already sent")) return t("errors.requestExists");
      if (msg.includes("already friends")) return t("errors.alreadyFriends");
      if (msg.includes("friend request")) return t("errors.cannotRequest");
      return t("errors.generic");
    case "unprocessable":
      return msg.includes("no longer friends") ? t("errors.tradeFailedFriends") : t("errors.tradeFailedItems");
    case "invalid":
      if (msg.includes("reset link")) return t("errors.resetInvalid");
      if (msg.includes("confirmation does not match")) return t("errors.deleteConfirm");
      if (msg.includes("offer is empty")) return t("errors.emptyTrade");
      if (msg.includes("block yourself")) return t("errors.selfBlock");
      if (msg.includes("yourself")) return t("errors.selfRequest");
      if (msg.includes("search query") || msg.includes('parameter "nickname"')) return t("errors.searchTooShort");
      if (msg.includes("password")) return t("errors.badPassword");
      if (msg.includes("nickname")) return t("errors.badNickname");
      if (msg.includes("email")) return t("errors.badEmail");
      if (msg.includes("pet name")) return t("errors.badPetName");
      return t("errors.invalid");
    default:
      return t("errors.generic");
  }
}