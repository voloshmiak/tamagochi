import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, type Avatar, type User } from "../../api/client";
import { errorText } from "../../api/errors";
import { Panel } from "../../components/Panel";
import { clearOfflineData } from "../offline/offline";
import { AVATARS } from "./avatars";

// FR-AUTH-05: зміна нікнейма й аватара, видалення облікового запису
export function ProfileSettings() {
  const { t } = useTranslation();
  const me = useQuery({ queryKey: ["me"], queryFn: api.me, retry: false });
  if (!me.data) return null;
  return (
    <Panel title={`👤 ${t("profile.title")}`}>
      <NicknameForm user={me.data} />
      <AvatarPicker user={me.data} />
      <DeleteAccount user={me.data} />
    </Panel>
  );
}

function useSaveProfile() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: api.updateMe,
    onSuccess: (user) => {
      qc.setQueryData(["me"], user);
      // друзі бачать новий нікнейм і аватар; свій список теж перечитуємо
      void qc.invalidateQueries({ queryKey: ["friends"] });
      void qc.invalidateQueries({ queryKey: ["leaderboard"] });
    },
  });
}

function NicknameForm({ user }: { user: User }) {
  const { t } = useTranslation();
  const [nickname, setNickname] = useState(user.nickname);
  const save = useSaveProfile();
  const changed = nickname.trim() !== user.nickname;

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (changed) save.mutate({ nickname: nickname.trim() });
  };

  return (
    <form onSubmit={onSubmit} className="flex flex-col gap-2">
      <label htmlFor="nickname" className="text-sm font-bold">
        {t("auth.nickname")}
      </label>
      <div className="flex gap-2">
        <input
          id="nickname"
          className="field"
          value={nickname}
          minLength={3}
          maxLength={20}
          required
          onChange={(e) => {
            save.reset();
            setNickname(e.target.value);
          }}
        />
        <button type="submit" disabled={!changed || save.isPending} className="chunky shrink-0 bg-mint [--edge:#23804a]">
          {t("profile.save")}
        </button>
      </div>
      {save.isSuccess && <p role="status" className="text-sm font-bold text-mint-deep">{t("profile.saved")}</p>}
      {save.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(save.error)}</p>}
    </form>
  );
}

function AvatarPicker({ user }: { user: User }) {
  const { t } = useTranslation();
  const save = useSaveProfile();

  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-2 text-sm font-bold">{t("profile.avatar")}</legend>
      <div className="grid grid-cols-4 gap-2">
        {(Object.keys(AVATARS) as Avatar[]).map((a) => (
          <button
            key={a}
            type="button"
            aria-pressed={user.avatar === a}
            aria-label={t(`profile.avatars.${a}`)}
            disabled={save.isPending}
            onClick={() => user.avatar !== a && save.mutate({ avatar: a })}
            className={`grid aspect-square place-items-center rounded-2xl text-3xl ${
              user.avatar === a ? "bg-mint ring-3 ring-mint-deep" : "bg-canvas hover:bg-blush"
            }`}
          >
            {AVATARS[a]}
          </button>
        ))}
      </div>
      {save.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(save.error)}</p>}
    </fieldset>
  );
}

function DeleteAccount({ user }: { user: User }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [confirm, setConfirm] = useState("");
  const remove = useMutation({
    mutationFn: () => api.deleteMe(confirm.trim()),
    onSuccess: async () => {
      // разом з акаунтом прибираємо й те, що лишилося в цьому браузері
      await clearOfflineData();
      try {
        localStorage.removeItem("tamagochi-ui");
      } catch {
        // сховище може бути недоступне — тоді нічого прибирати
      }
      window.location.replace("/?deleted=1");
    },
  });
  const matches = confirm.trim().toLowerCase() === user.nickname.toLowerCase();

  if (!open) {
    return (
      <button type="button" onClick={() => setOpen(true)} className="self-start text-sm font-bold text-coral-deep underline">
        {t("profile.delete")}
      </button>
    );
  }

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (matches) remove.mutate();
  };

  return (
    <form onSubmit={onSubmit} className="flex flex-col gap-2 rounded-xl bg-blush px-3 py-3">
      <p className="text-sm font-bold">{t("profile.deleteTitle")}</p>
      <p className="text-sm">{t("profile.deleteWarning")}</p>
      <label htmlFor="delete-confirm" className="text-sm">
        {t("profile.deleteConfirm", { nickname: user.nickname })}
      </label>
      <input
        id="delete-confirm"
        className="field"
        value={confirm}
        autoComplete="off"
        onChange={(e) => setConfirm(e.target.value)}
        autoFocus
      />
      {remove.error && <p role="alert" className="text-sm font-bold text-coral-deep">{errorText(remove.error)}</p>}
      <div className="flex flex-wrap gap-2">
        <button type="submit" disabled={!matches || remove.isPending} className="chunky bg-lilac-deep text-white [--edge:#3f2a85]">
          {t("profile.deleteButton")}
        </button>
        <button
          type="button"
          onClick={() => {
            setOpen(false);
            setConfirm("");
          }}
          className="chunky bg-white [--edge:rgba(0,0,0,.15)]"
        >
          {t("profile.cancel")}
        </button>
      </div>
    </form>
  );
}