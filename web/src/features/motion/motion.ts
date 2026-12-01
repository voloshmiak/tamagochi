import { useSyncExternalStore } from "react";
import { useUI } from "../../store/ui";

// NFR-USA-04: анімації вимикаються за системним prefers-reduced-motion
// або за перемикачем «Менше анімації» в налаштуваннях щоденника (він має пріоритет).
const media = window.matchMedia("(prefers-reduced-motion: reduce)");

const subscribeMedia = (cb: () => void) => {
  media.addEventListener("change", cb);
  return () => media.removeEventListener("change", cb);
};

const reduced = (pref: boolean | null) => pref ?? media.matches;

function apply() {
  document.documentElement.dataset.motion = reduced(useUI.getState().reduceMotion) ? "reduce" : "full";
}

/** Ставить data-motion на <html> до першого рендера і тримає його актуальним. */
export function initMotion() {
  apply();
  useUI.subscribe(apply);
  media.addEventListener("change", apply);
}

/** Чи зараз анімації вимкнені (з урахуванням і перемикача, і системи). */
export function useReducedMotion(): boolean {
  const pref = useUI((s) => s.reduceMotion);
  const system = useSyncExternalStore(subscribeMedia, () => media.matches);
  return pref ?? system;
}