import { lazy, Suspense, useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "./api/client";
import { Footer } from "./components/Footer";
import { Header } from "./components/Header";
import { MusicPlayer } from "./components/MusicPlayer";
import { OfflineBanner } from "./components/OfflineBanner";
import { clearOfflineData } from "./features/offline/offline";
import { HomePage } from "./features/home/HomePage";
import { useUI } from "./store/ui";
import { useRealtime } from "./features/realtime/useRealtime";

const loadAuth = () => import("./features/auth/AuthForm");
const loadShop = () => import("./features/shop/ShopPage");
const loadPlay = () => import("./features/play/PlayPage");
const loadDiary = () => import("./features/diary/DiaryPage");

const AuthForm = lazy(() => loadAuth().then((m) => ({ default: m.AuthForm })));
const ResetPasswordForm = lazy(() => loadAuth().then((m) => ({ default: m.ResetPasswordForm })));

// посилання з листа скидання пароля: #reset=<токен> (FR-AUTH-04)
function takeResetToken(): string | null {
  const match = /^#reset=([0-9a-f]+)$/.exec(window.location.hash);
  if (!match) return null;
  window.history.replaceState(null, "", window.location.pathname + window.location.search);
  return match[1];
}
const ShopPage = lazy(() => loadShop().then((m) => ({ default: m.ShopPage })));
const PlayPage = lazy(() => loadPlay().then((m) => ({ default: m.PlayPage })));
const DiaryPage = lazy(() => loadDiary().then((m) => ({ default: m.DiaryPage })));

export function App() {
  const qc = useQueryClient();
  const tab = useUI((s) => s.tab);
  const [resetToken, setResetToken] = useState(takeResetToken);
  const me = useQuery({ queryKey: ["me"], queryFn: api.me, retry: false });
  useRealtime(me.data?.id);
  const pet = useQuery({ queryKey: ["pet"], queryFn: api.myPet, retry: false, enabled: !!me.data });
  const hasPet = !!pet.data;
  const logout = useMutation({
    mutationFn: api.logout,
    onSuccess: () => {
      qc.clear();
      void clearOfflineData();
    },
  });

  // коли сторінка завантажилась, тихо підтягуємо інші вкладки,
  // щоб service worker їх закешував і вони відкривались без мережі
  useEffect(() => {
    if (!navigator.onLine) return;
    const timer = window.setTimeout(() => {
      void loadAuth();
      void loadShop();
      void loadPlay();
      void loadDiary();
    }, 3000);
    return () => window.clearTimeout(timer);
  }, []);

  return (
    <div className="flex min-h-dvh flex-col">
      <MusicPlayer />
      <OfflineBanner />
      <Header user={me.data ?? undefined} hasPet={hasPet} onLogout={() => logout.mutate()} />
      <main className="mx-auto w-full max-w-[1280px] flex-1 px-4 py-6">
        <Suspense fallback={null}>
        {resetToken ? (
          <ResetPasswordForm token={resetToken} onDone={() => setResetToken(null)} />
        ) : me.isLoading ? null : !me.data ? (
          <AuthForm />
        ) : tab === "room" || !hasPet ? (
          <HomePage />
        ) : tab === "shop" ? (
          <ShopPage />
        ) : tab === "play" ? (
          <PlayPage />
        ) : (
          <DiaryPage />
        )}
        </Suspense>
      </main>
      <Footer />
    </div>
  );
}