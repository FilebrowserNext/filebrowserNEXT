<template>
  <errors v-if="error" :errorCode="error.status" />
  <div class="row" v-else>
    <div class="column activity-column">
      <div class="card">
        <div class="card-title">
          <h2>{{ t("settings.activity") }}</h2>
        </div>

        <div class="card-content">
          <p>{{ t("activity.hint") }}</p>
        </div>

        <div class="card-content full activity" v-if="rows.length > 0">
          <table>
            <tr>
              <th>{{ t("settings.username") }}</th>
              <th>{{ t("activity.ip") }}</th>
              <th>{{ t("activity.current") }}</th>
              <th>{{ t("activity.lastSeen") }}</th>
              <th>↓</th>
              <th>↑</th>
            </tr>

            <tr v-for="row in rows" :key="row.key">
              <td :data-label="t('settings.username')">
                {{ row.username || t("activity.anonymous") }}
              </td>
              <td :data-label="t('activity.ip')">{{ row.ip }}</td>
              <td :data-label="t('activity.current')" class="path">
                {{ t(`activity.${row.action || "idle"}`) }}
                <template v-if="row.path"> · {{ row.path }}</template>
              </td>
              <td :data-label="t('activity.lastSeen')">
                {{ dayjs(row.lastSeen * 1000).fromNow() }}
              </td>
              <td class="traffic" data-label="↓">
                {{ speed(row.downSpeed) }}
                <small>{{ filesize(row.sent) }}</small>
              </td>
              <td class="traffic" data-label="↑">
                {{ speed(row.upSpeed) }}
                <small>{{ filesize(row.received) }}</small>
              </td>
            </tr>
          </table>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import * as api from "@/api/activity";
import { StatusError } from "@/api/utils";
import { withSpeeds, type ActivityRow } from "@/utils/activity";
import Errors from "@/views/Errors.vue";
import dayjs from "dayjs";
import { filesize } from "filesize";
import { onMounted, onUnmounted, ref } from "vue";
import { useI18n } from "vue-i18n";

const interval = 5000;
const { t } = useI18n();

const error = ref<StatusError | null>(null);
const rows = ref<ActivityRow[]>([]);

let timer: number | undefined;
let polledAt = 0;
let stopped = false;

const speed = (value: number) => `${filesize(Math.round(value))}/s`;

const poll = async () => {
  if (document.hidden) {
    timer = window.setTimeout(poll, interval);
    return;
  }
  try {
    const records = await api.list();
    const now = Date.now();
    rows.value = withSpeeds(records, rows.value, (now - polledAt) / 1000);
    polledAt = now;
    error.value = null;
  } catch (err) {
    if (err instanceof StatusError) error.value = err;
    else console.warn(err);
  }
  if (!stopped) timer = window.setTimeout(poll, interval);
};

onMounted(poll);
onUnmounted(() => {
  stopped = true;
  window.clearTimeout(timer);
});
</script>

<style scoped>
/* Six columns do not fit in the half-width settings column. */
.dashboard .row > .column.activity-column {
  width: 100%;
}

.activity th,
.activity td {
  padding: 0.75em;
  vertical-align: top;
}

.activity td.path {
  overflow-wrap: anywhere;
}

.traffic small {
  display: block;
  opacity: 0.7;
}

/* Too narrow for a table: one block per person, nothing to scroll sideways. */
@media (max-width: 1100px) {
  .activity table,
  .activity tbody,
  .activity tr,
  .activity td {
    display: block;
  }

  .activity tr:first-child {
    display: none;
  }

  .activity tr {
    padding: 0.5em 0;
    border-bottom: 1px solid var(--divider);
  }

  .activity td {
    display: grid;
    grid-template-columns: minmax(8em, 40%) 1fr;
    gap: 1em;
    padding: 0.25em 1em;
    text-align: left;
  }

  .activity td::before {
    content: attr(data-label);
    opacity: 0.7;
  }

  .traffic small {
    grid-column: 2;
  }
}
</style>
