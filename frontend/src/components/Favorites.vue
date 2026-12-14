<template>
  <div v-if="store.items.length > 0" class="favorites">
    <p class="favorites__title">{{ t("favorites.title") }}</p>
    <div v-for="item in store.items" :key="item.path" class="favorites__row">
      <button class="action" :title="item.path" @click="open(item)">
        <i class="material-icons">{{
          item.isDir ? "folder" : "insert_drive_file"
        }}</i>
        <span>{{ item.path.split("/").pop() }}</span>
      </button>
      <button
        class="favorites__remove"
        :title="t('favorites.remove')"
        :aria-label="t('favorites.remove')"
        @click="toggle(item.path)"
      >
        <i class="material-icons">close</i>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import type { Favorite } from "@/api/favorites";
import { useFavoritesStore } from "@/stores/favorites";
import { useLayoutStore } from "@/stores/layout";
import { inject, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";

const $showError = inject<IToastError>("$showError")!;
const { t } = useI18n();
const router = useRouter();
const store = useFavoritesStore();
const layoutStore = useLayoutStore();

const open = (item: Favorite) => {
  const path = item.path.split("/").map(encodeURIComponent).join("/");
  router.push({ path: `/files${path}${item.isDir ? "/" : ""}` });
  layoutStore.closeHovers();
};

const toggle = (path: string) => store.toggle(path).catch($showError);

onMounted(() => store.load().catch($showError));
</script>

<style scoped>
.favorites__title {
  margin: 0;
  padding: 0.75em 1.5em 0.25em;
  font-size: 0.8em;
  opacity: 0.6;
}

.favorites__row {
  display: flex;
  align-items: center;
}

.favorites__row .action {
  flex: 1;
  width: auto;
  min-width: 0;
}

.favorites__remove {
  background: none;
  border: 0;
  color: inherit;
  cursor: pointer;
  opacity: 0.4;
}

.favorites__remove:hover,
.favorites__remove:focus-visible {
  opacity: 1;
}

.favorites__remove i {
  font-size: 1.1em;
}
</style>
