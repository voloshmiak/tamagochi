import { useEffect, useState } from "react";

// має збігатися з API_CACHE у public/sw.js
const API_CACHE = "tamagochi-api";

export function useOnline(): boolean {
  const [online, setOnline] = useState(navigator.onLine);

  useEffect(() => {
    const update = () => setOnline(navigator.onLine);
    window.addEventListener("online", update);
    window.addEventListener("offline", update);
    return () => {
      window.removeEventListener("online", update);
      window.removeEventListener("offline", update);
    };
  }, []);

  return online;
}

// після виходу з акаунта прибираємо збережені відповіді API,
// щоб наступний користувач у цьому браузері їх не побачив
export async function clearOfflineData() {
  if ("caches" in window) {
    await caches.delete(API_CACHE);
  }
}