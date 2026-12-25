<template>
  <div class="permissions-section">
    <h3>{{ $t("settings.permissions") }}</h3>
    <p class="small">{{ $t("settings.permissionsHelp") }}</p>

    <label
      class="permission-row permission-row--admin"
      :class="{ 'is-checked': admin }"
    >
      <input type="checkbox" v-model="admin" />
      <span>{{ $t("settings.administrator") }}</span>
    </label>

    <div class="permissions-grid">
      <label class="permission-row" :class="{ 'is-disabled': admin }">
        <input type="checkbox" :disabled="admin" v-model="perm.create" />
        <span>{{ $t("settings.perm.create") }}</span>
      </label>
      <label class="permission-row" :class="{ 'is-disabled': admin }">
        <input type="checkbox" :disabled="admin" v-model="perm.delete" />
        <span>{{ $t("settings.perm.delete") }}</span>
      </label>
      <label
        class="permission-row"
        :class="{ 'is-disabled': admin || perm.share }"
      >
        <input
          type="checkbox"
          :disabled="admin || perm.share"
          v-model="perm.download"
        />
        <span>{{ $t("settings.perm.download") }}</span>
      </label>
      <label class="permission-row" :class="{ 'is-disabled': admin }">
        <input type="checkbox" :disabled="admin" v-model="perm.modify" />
        <span>{{ $t("settings.perm.modify") }}</span>
      </label>
      <label
        v-if="isExecEnabled"
        class="permission-row"
        :class="{ 'is-disabled': admin }"
      >
        <input type="checkbox" :disabled="admin" v-model="perm.execute" />
        <span>{{ $t("settings.perm.execute") }}</span>
      </label>
      <label class="permission-row" :class="{ 'is-disabled': admin }">
        <input type="checkbox" :disabled="admin" v-model="perm.rename" />
        <span>{{ $t("settings.perm.rename") }}</span>
      </label>
      <label class="permission-row" :class="{ 'is-disabled': admin }">
        <input type="checkbox" :disabled="admin" v-model="perm.share" />
        <span>{{ $t("settings.perm.share") }}</span>
      </label>
    </div>
  </div>
</template>

<script>
import { enableExec } from "@/utils/constants";
export default {
  name: "permissions",
  props: ["perm"],
  computed: {
    admin: {
      get() {
        return this.perm.admin;
      },
      set(value) {
        if (value) {
          for (const key in this.perm) {
            this.perm[key] = true;
          }
        }

        this.perm.admin = value;
      },
    },
    isExecEnabled: () => enableExec,
  },
  watch: {
    perm: {
      deep: true,
      handler() {
        if (this.perm.share === true) {
          this.perm.download = true;
        }
      },
    },
  },
};
</script>

<style scoped>
.permissions-section {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.permissions-grid {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--borderPrimary);
  border-radius: var(--radius-md);
  overflow: hidden;
}

.permission-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-direction: row-reverse;
  gap: 0.75rem;
  padding: 0.65rem 0.9rem;
  margin: 0;
  border-top: 1px solid var(--borderPrimary);
  color: var(--textSecondary);
  font-size: 0.92rem;
  cursor: pointer;
  transition: background-color 0.15s ease;
}

.permissions-grid .permission-row:first-child {
  border-top: 0;
}

.permission-row:hover {
  background: var(--hover);
}

.permission-row input[type="checkbox"] {
  appearance: none;
  -webkit-appearance: none;
  position: relative;
  width: 2.35rem;
  height: 1.35rem;
  margin: 0;
  flex-shrink: 0;
  border-radius: var(--radius-full);
  background: var(--borderSecondary);
  cursor: pointer;
  transition: background 0.2s ease, box-shadow 0.2s ease;
}

.permission-row input[type="checkbox"]::after {
  content: "";
  position: absolute;
  top: 2px;
  left: 2px;
  width: calc(1.35rem - 4px);
  height: calc(1.35rem - 4px);
  border-radius: 50%;
  background: #ffffff;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.22);
  transition: transform 0.2s cubic-bezier(0.4, 0, 0.2, 1);
}

.permission-row input[type="checkbox"]:checked {
  background: var(--primary-gradient);
  box-shadow: 0 2px 8px rgba(99, 102, 241, 0.35);
}

.permission-row input[type="checkbox"]:checked::after {
  transform: translateX(1rem);
}

.permission-row input[type="checkbox"]:disabled {
  cursor: not-allowed;
}

.permission-row--admin {
  border: 1px solid var(--borderPrimary);
  border-radius: var(--radius-md);
  font-weight: 600;
  background: var(--surfaceSecondary);
}

.permission-row--admin.is-checked {
  border-color: var(--primary);
  background: var(--primary-light);
  color: var(--primary);
}

.permission-row.is-disabled {
  opacity: 0.6;
  cursor: default;
}
</style>
