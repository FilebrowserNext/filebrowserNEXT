import { defineStore } from "pinia";
import * as api from "@/api/favorites";

// Bumped on logout, so an answer still in flight for the previous account is
// dropped instead of being shown to the next one.
let session = 0;

export const useFavoritesStore = defineStore("favorites", {
  state: (): { items: api.Favorite[] } => ({ items: [] }),
  getters: {
    has: (state) => (path: string) =>
      state.items.some((item) => item.path === trimSlash(path)),
  },
  actions: {
    async load() {
      const asked = session;
      const items = await api.list();
      if (asked === session) this.items = items;
    },
    async toggle(path: string) {
      const asked = session;
      const items = await api.set(trimSlash(path), !this.has(path));
      if (asked === session) this.items = items;
    },
    clear() {
      session++;
      this.items = [];
    },
  },
});

// The server stores folders without their trailing slash.
function trimSlash(path: string) {
  return path.length > 1 ? path.replace(/\/+$/, "") : path;
}
