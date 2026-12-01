import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, oauthStartURL, type AuthProvider } from "../../api/client";
import { errorText } from "../../api/errors";

const OAUTH_MESSAGES: Record<string, string> = {
  error: "auth.oauthError",
  denied: "auth.oauthDenied",
  no_email: "auth.oauthNoEmail",
};

function takeOAuthResult(): string | null {
  const params = new URLSearchParams(window.location.search);
  const result = params.get("oauth");
  if (!result) return null;
  params.delete("oauth");
  const query = params.toString();
  window.history.replaceState(null, "", window.location.pathname + (query ? `?${query}` : "") + window.location.hash);
  return OAUTH_MESSAGES[result] ?? OAUTH_MESSAGES.error;
}

// після видалення акаунта (FR-AUTH-05) застосунок відкривається з ?deleted=1
function takeDeletedNotice(): boolean {
  const params = new URLSearchParams(window.location.search);
  if (params.get("deleted") !== "1") return false;
  params.delete("deleted");
  const query = params.toString();
  window.history.replaceState(null, "", window.location.pathname + (query ? `?${query}` : "") + window.location.hash);
  return true;
}

const PROVIDER_LABELS: Record<AuthProvider, string> = { google: "auth.withGoogle", github: "auth.withGithub" };

export function AuthForm() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [mode, setMode] = useState<"login" | "register" | "forgot">("login");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [nickname, setNickname] = useState("");
  const [oauthMessage] = useState(takeOAuthResult);
  const [deleted] = useState(takeDeletedNotice);
  const providers = useQuery({ queryKey: ["auth-providers"], queryFn: api.authProviders, staleTime: Infinity });

  const submit = useMutation({
    mutationFn: async () => {
      if (mode === "register") await api.register(email, password, nickname);
      return api.login(email, password);
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["me"] }),
  });

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    submit.mutate();
  };

  if (mode === "forgot") return <ForgotPasswordForm initialEmail={email} onBack={() => setMode("login")} />;

  const errorMessage = submit.error ? errorText(submit.error) : null;
  const list = providers.data?.providers ?? [];

  return (
    <form className="card mx-auto flex max-w-sm flex-col gap-3" onSubmit={onSubmit}>
      <h1 className="text-2xl">{t("auth.title")}</h1>
      {deleted && <p role="status" className="text-sm font-bold text-mint-deep">{t("profile.deletedNotice")}</p>}
      {oauthMessage && <p role="alert" className="text-sm font-bold text-coral-deep">{t(oauthMessage)}</p>}
      <input className="field" type="email" placeholder={t("auth.email")} value={email} maxLength={254} onChange={(e) => setEmail(e.target.value)} required />
      <input
        className="field"
        type="password"
        placeholder={t("auth.password")}
        value={password}
        minLength={8}
        maxLength={72}
        onChange={(e) => setPassword(e.target.value)}
        required
      />
      {mode === "register" && (
        <input
          className="field"
          placeholder={t("auth.nickname")}
          value={nickname}
          minLength={3}
          maxLength={20}
          onChange={(e) => setNickname(e.target.value)}
          required
        />
      )}
      {mode === "login" && (
        <button type="button" className="self-end text-sm font-bold text-lilac-deep underline" onClick={() => setMode("forgot")}>
          {t("auth.forgot")}
        </button>
      )}
      {errorMessage && <p role="alert" className="text-sm font-bold text-coral-deep">{errorMessage}</p>}
      <button type="submit" disabled={submit.isPending} className="chunky justify-center bg-coral [--edge:#c4573a]">
        {mode === "login" ? t("auth.login") : t("auth.register")}
      </button>
      {list.length > 0 && (
        <>
          <p className="text-center text-xs font-bold uppercase text-muted">{t("auth.or")}</p>
          {list.map((p) => (
            <a key={p} href={oauthStartURL(p)} className="chunky justify-center bg-lilac [--edge:#6a48c9]">
              {t(PROVIDER_LABELS[p])}
            </a>
          ))}
        </>
      )}
      <button type="button" className="text-sm font-bold text-lilac-deep underline" onClick={() => setMode(mode === "login" ? "register" : "login")}>
        {mode === "login" ? t("auth.toRegister") : t("auth.toLogin")}
      </button>
    </form>
  );
}

// FR-AUTH-04: запит листа зі скиданням пароля. Відповідь однакова для будь-якого email,
// тому й повідомлення не каже, чи є такий акаунт.
function ForgotPasswordForm({ initialEmail, onBack }: { initialEmail: string; onBack: () => void }) {
  const { t } = useTranslation();
  const [email, setEmail] = useState(initialEmail);
  const send = useMutation({ mutationFn: api.forgotPassword });

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    send.mutate(email.trim());
  };

  return (
    <form className="card mx-auto flex max-w-sm flex-col gap-3" onSubmit={onSubmit}>
      <h1 className="text-2xl">{t("auth.forgotTitle")}</h1>
      {send.isSuccess ? (
        <p role="status" className="text-sm font-bold text-mint-deep">{t("auth.forgotSent", { email: email.trim() })}</p>
      ) : (
        <>
          <p className="text-sm text-muted">{t("auth.forgotHint")}</p>
          <input
            className="field"
            type="email"
            aria-label={t("auth.email")}
            placeholder={t("auth.email")}
            value={email}
            maxLength={254}
            onChange={(e) => setEmail(e.target.value)}
            required
            autoFocus
          />
          {send.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(send.error)}</p>}
          <button type="submit" disabled={send.isPending} className="chunky justify-center bg-coral [--edge:#c4573a]">
            {t("auth.forgotSend")}
          </button>
        </>
      )}
      <button type="button" className="text-sm font-bold text-lilac-deep underline" onClick={onBack}>
        {t("auth.toLogin")}
      </button>
    </form>
  );
}

// FR-AUTH-04: новий пароль за посиланням з листа
export function ResetPasswordForm({ token, onDone }: { token: string; onDone: () => void }) {
  const { t } = useTranslation();
  const [password, setPassword] = useState("");
  const [repeat, setRepeat] = useState("");
  const reset = useMutation({ mutationFn: () => api.resetPassword(token, password) });
  const mismatch = repeat.length > 0 && repeat !== password;

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (password === repeat) reset.mutate();
  };

  if (reset.isSuccess) {
    return (
      <div className="card mx-auto flex max-w-sm flex-col gap-3">
        <h1 className="text-2xl">{t("auth.resetTitle")}</h1>
        <p role="status" className="text-sm font-bold text-mint-deep">{t("auth.resetDone")}</p>
        <button type="button" onClick={onDone} className="chunky justify-center bg-coral [--edge:#c4573a]">
          {t("auth.login")}
        </button>
      </div>
    );
  }

  return (
    <form className="card mx-auto flex max-w-sm flex-col gap-3" onSubmit={onSubmit}>
      <h1 className="text-2xl">{t("auth.resetTitle")}</h1>
      <input
        className="field"
        type="password"
        autoComplete="new-password"
        aria-label={t("auth.newPassword")}
        placeholder={t("auth.newPassword")}
        value={password}
        minLength={8}
        maxLength={72}
        onChange={(e) => setPassword(e.target.value)}
        required
        autoFocus
      />
      <input
        className="field"
        type="password"
        autoComplete="new-password"
        aria-label={t("auth.repeatPassword")}
        placeholder={t("auth.repeatPassword")}
        value={repeat}
        minLength={8}
        maxLength={72}
        onChange={(e) => setRepeat(e.target.value)}
        required
      />
      {mismatch && <p role="alert" className="text-sm font-bold text-coral-deep">{t("auth.passwordsDiffer")}</p>}
      {reset.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(reset.error)}</p>}
      <button type="submit" disabled={reset.isPending || mismatch} className="chunky justify-center bg-coral [--edge:#c4573a]">
        {t("auth.resetSave")}
      </button>
      <button type="button" className="text-sm font-bold text-lilac-deep underline" onClick={onDone}>
        {t("auth.toLogin")}
      </button>
    </form>
  );
}