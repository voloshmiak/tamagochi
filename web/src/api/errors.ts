import i18n from "../i18n";
import { ApiError } from "./client";

export function errorText(err: unknown): string {
  const t = i18n.t;
  if (!(err instanceof ApiError)) return t("errors.network");

  const msg = err.message.toLowerCase();
  const minutes = Math.max(1, Math.ceil(err.retryAfter / 60));

  switch (err.code) {
    case "rate_limited":
      return t("auth.tooMany", { minutes });
    case "offline":
      return t("errors.network");
    case "cooldown":
      return err.retryAfter < 60 ? t("errors.waitSeconds", { s: err.retryAfter }) : t("errors.waitMinutes", { minutes });
    case "unauthorized":
      return msg.includes("invalid email or password") ? t("errors.invalidCredentials") : t("errors.sessionExpired");
    case "forbidden":
      return t("errors.forbidden");
    case "not_found":
      return t("errors.notFound");
    case "conflict":
      if (msg.includes("email already")) return t("errors.emailTaken");
      if (msg.includes("nickname already")) return t("errors.nicknameTaken");
      if (msg.includes("already has a pet")) return t("errors.petExists");
      if (msg.includes("no item")) return t("errors.noItem");
      return t("errors.generic");
    case "invalid":
      if (msg.includes("password")) return t("errors.badPassword");
      if (msg.includes("nickname")) return t("errors.badNickname");
      if (msg.includes("email")) return t("errors.badEmail");
      if (msg.includes("pet name")) return t("errors.badPetName");
      return t("errors.invalid");
    default:
      return t("errors.generic");
  }
}