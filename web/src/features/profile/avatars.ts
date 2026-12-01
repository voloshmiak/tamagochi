import type { Avatar } from "../../api/client";

// Готові аватари (FR-AUTH-05); перелік збігається з enum Avatar в api/openapi.yaml
export const AVATARS: Record<Avatar, string> = {
  cat: "🐱",
  fox: "🦊",
  bunny: "🐰",
  bear: "🐻",
  panda: "🐼",
  frog: "🐸",
  owl: "🦉",
  chick: "🐥",
};

export const avatarEmoji = (a?: Avatar) => (a ? AVATARS[a] : undefined) ?? AVATARS.cat;