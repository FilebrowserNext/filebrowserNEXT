<template>
  <div class="row">
    <div class="column">
      <form class="card" @submit="updateSettings">
        <div class="card-title">
          <h2>{{ t("settings.profileSettings") }}</h2>
        </div>

        <div class="card-content">
          <p>
            <input type="checkbox" name="hideDotfiles" v-model="hideDotfiles" />
            {{ t("settings.hideDotfiles") }}
          </p>
          <p>
            <input type="checkbox" name="singleClick" v-model="singleClick" />
            {{ t("settings.singleClick") }}
          </p>
          <p>
            <input
              type="checkbox"
              name="redirectAfterCopyMove"
              v-model="redirectAfterCopyMove"
            />
            {{ t("settings.redirectAfterCopyMove") }}
          </p>
          <p>
            <input type="checkbox" name="dateFormat" v-model="dateFormat" />
            {{ t("settings.setDateFormat") }}
          </p>
          <h3>{{ t("settings.language") }}</h3>
          <languages
            class="input input--block"
            v-model:locale="locale"
          ></languages>

          <h3>{{ t("settings.themes.title") }}</h3>
          <select
            class="input input--block"
            name="theme"
            :value="themeChoice"
            @change="changeTheme"
          >
            <option value="system">{{ t("settings.themes.default") }}</option>
            <option value="light">{{ t("settings.themes.light") }}</option>
            <option value="dark">{{ t("settings.themes.dark") }}</option>
          </select>

          <h3>{{ t("settings.aceEditorTheme") }}</h3>
          <AceEditorTheme
            class="input input--block"
            v-model:aceEditorTheme="aceEditorTheme"
            id="aceTheme"
          ></AceEditorTheme>
        </div>

        <div class="card-action">
          <input
            class="button button--flat"
            type="submit"
            name="submitProfile"
            :value="t('buttons.update')"
          />
        </div>
      </form>
    </div>

    <div v-if="!noAuth" class="column profile-security-column">
      <section class="card profile-security-actions">
        <div class="security-action-list">
          <div v-if="!authStore.user?.lockPassword" class="security-action-row">
            <span class="security-action-icon" aria-hidden="true">
              <i class="material-icons">lock</i>
            </span>
            <div class="security-action-body">
              <span class="security-action-title">{{
                t("settings.changePassword")
              }}</span>
            </div>
            <button
              class="button security-action-btn"
              type="button"
              @click="passwordModalOpen = true"
            >
              {{ t("buttons.update") }}
            </button>
          </div>

          <div class="security-action-row">
            <span class="security-action-icon" aria-hidden="true">
              <i class="material-icons">verified_user</i>
            </span>
            <div class="security-action-body">
              <span class="security-action-title">{{
                t("settings.multiFactorAuthentication")
              }}</span>
              <span class="security-action-desc">
                <template v-if="mfaStatus.totp || mfaStatus.passkeys > 0">
                  <span v-if="mfaStatus.totp" class="security-badge">{{
                    t("settings.totpEnabled")
                  }}</span>
                  <span v-if="mfaStatus.passkeys > 0" class="security-badge">{{
                    t("settings.passkeysRegistered", {
                      count: mfaStatus.passkeys,
                    })
                  }}</span>
                </template>
                <template v-else>{{ t("settings.mfaDescription") }}</template>
              </span>
            </div>
            <button
              class="button security-action-btn"
              type="button"
              @click="mfaModalOpen = true"
            >
              {{ t("sidebar.settings") }}
            </button>
          </div>

          <div class="security-action-row">
            <span class="security-action-icon" aria-hidden="true">
              <i class="material-icons">vpn_key</i>
            </span>
            <div class="security-action-body">
              <span class="security-action-title">{{
                t("settings.apiTokens")
              }}</span>
              <span class="security-action-desc">{{
                t("settings.apiTokensDescription")
              }}</span>
            </div>
            <button
              class="button security-action-btn"
              type="button"
              @click="openTokensModal"
            >
              {{ t("sidebar.settings") }}
            </button>
          </div>
        </div>
      </section>
    </div>
  </div>

  <base-modal v-if="tokensModalOpen" @closed="closeTokensModal">
    <div class="card floating profile-modal">
      <div class="card-title">
        <h2>{{ t("settings.apiTokens") }}</h2>
      </div>
      <div class="card-content">
        <p>{{ t("settings.apiTokensDescription") }}</p>
        <form class="api-token-form" @submit.prevent="createApiToken">
          <input
            class="input input--block"
            type="text"
            v-model="newTokenName"
            :placeholder="t('settings.apiTokenName')"
            maxlength="100"
            required
          />
          <div class="api-token-scopes">
            <label>
              <input type="checkbox" value="read" v-model="newTokenScopes" />
              read
            </label>
            <label>
              <input type="checkbox" value="write" v-model="newTokenScopes" />
              write
            </label>
            <label v-if="authStore.user?.perm.admin">
              <input type="checkbox" value="admin" v-model="newTokenScopes" />
              admin
            </label>
          </div>
          <label class="api-token-expiry-label">
            {{ t("settings.apiTokenExpiryDays") }}
            <input
              class="input input--block"
              type="number"
              min="0"
              max="3650"
              v-model.number="newTokenDays"
              :placeholder="t('settings.apiTokenExpiryDays')"
            />
          </label>
          <button class="button button--flat" type="submit">
            {{ t("settings.apiTokenCreate") }}
          </button>
        </form>

        <div v-if="createdTokenSecret" class="api-token-secret">
          <p>{{ t("settings.apiTokenCreatedOnce") }}</p>
          <code class="mfa-setup-uri">{{ createdTokenSecret }}</code>
          <button
            class="button button--flat"
            type="button"
            @click="copyCreatedToken"
          >
            {{ t("buttons.copy") }}
          </button>
        </div>

        <ul v-if="apiTokens.length > 0" class="api-token-list">
          <li v-for="tok in apiTokens" :key="tok.id" class="api-token-item">
            <div>
              <strong>{{ tok.name }}</strong>
              <div class="api-token-meta">
                <code>{{ tok.prefix }}</code>
                · {{ tok.scopes.join(", ") }}
                <span v-if="tok.expiresAt">
                  · {{ tok.expiresAt.slice(0, 10) }}
                </span>
              </div>
            </div>
            <button
              class="button button--flat button--red"
              type="button"
              :disabled="deletingTokenId === tok.id"
              @click="revokeApiToken(tok.id)"
            >
              {{ t("buttons.delete") }}
            </button>
          </li>
        </ul>
      </div>
      <div class="card-action">
        <button
          class="button button--flat button--grey"
          type="button"
          @click="closeTokensModal"
        >
          {{ t("buttons.close") }}
        </button>
      </div>
    </div>
  </base-modal>

  <base-modal v-if="passwordModalOpen" @closed="closePasswordModal">
    <form class="card floating profile-modal" @submit="updatePassword">
      <div class="card-title">
        <h2>{{ t("settings.changePassword") }}</h2>
      </div>
      <div class="card-content">
        <input
          id="focus-prompt"
          :class="passwordClass"
          type="password"
          :placeholder="t('settings.newPassword')"
          v-model="password"
          name="password"
          required
        />
        <input
          :class="passwordClass"
          type="password"
          :placeholder="t('settings.newPasswordConfirm')"
          v-model="passwordConf"
          name="passwordConf"
          required
        />
        <input
          v-if="isCurrentPasswordRequired"
          class="input input--block"
          type="password"
          :placeholder="t('settings.currentPassword')"
          v-model="currentPassword"
          name="current_password"
          autocomplete="current-password"
          required
        />
      </div>
      <div class="card-action">
        <button
          class="button button--flat button--grey"
          type="button"
          @click="closePasswordModal"
        >
          {{ t("buttons.cancel") }}
        </button>
        <button class="button button--flat" type="submit">
          {{ t("buttons.update") }}
        </button>
      </div>
    </form>
  </base-modal>

  <base-modal v-if="mfaModalOpen" @closed="closeMFAModal">
    <form class="card floating profile-modal" @submit.prevent="enableTOTP">
      <div class="card-title">
        <h2>{{ t("settings.multiFactorAuthentication") }}</h2>
      </div>
      <div class="card-content">
        <p>{{ t("settings.mfaDescription") }}</p>
        <input
          id="focus-prompt"
          class="input input--block"
          type="password"
          autocomplete="current-password"
          v-model="mfaPassword"
          :placeholder="t('settings.currentPassword')"
        />
        <template v-if="totpSetup === ''">
          <button class="button button--flat" type="submit">
            {{ t("settings.enableTotp") }}
          </button>
        </template>
        <template v-else>
          <qrcode-vue :value="totpSetup" :size="256" level="M" />
          <p class="mfa-setup-uri">{{ totpSetup }}</p>
          <input
            class="input input--block"
            inputmode="numeric"
            maxlength="6"
            v-model="totpCode"
            :placeholder="t('login.totpCode')"
          />
          <button
            class="button button--flat"
            type="button"
            @click="confirmTOTP"
          >
            {{ t("login.verifyTotp") }}
          </button>
        </template>
        <button class="button button--flat" type="button" @click="addPasskey">
          {{ t("settings.addPasskey") }}
        </button>
        <p v-if="mfaStatus.totp">{{ t("settings.totpEnabled") }}</p>
        <p v-if="mfaStatus.passkeys > 0">
          {{ t("settings.passkeysRegistered", { count: mfaStatus.passkeys }) }}
        </p>
      </div>
      <div class="card-action">
        <button
          class="button button--flat button--grey"
          type="button"
          @click="closeMFAModal"
        >
          {{ t("buttons.close") }}
        </button>
      </div>
    </form>
  </base-modal>
</template>

<script setup lang="ts">
import { useAuthStore } from "@/stores/auth";
import { useLayoutStore } from "@/stores/layout";
import { users as api } from "@/api";
import * as mfa from "@/api/mfa";
import * as tokensApi from "@/api/tokens";
import * as auth from "@/utils/auth";
import AceEditorTheme from "@/components/settings/AceEditorTheme.vue";
import Languages from "@/components/settings/Languages.vue";
import BaseModal from "@/components/prompts/BaseModal.vue";
import QrcodeVue from "qrcode.vue";
import { computed, inject, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { authMethod, noAuth } from "@/utils/constants";
import {
  getThemeChoice,
  setThemeChoice,
  type ThemeChoice,
} from "@/utils/themePreference";

const layoutStore = useLayoutStore();
const authStore = useAuthStore();
const { t } = useI18n();

const $showSuccess = inject<IToastSuccess>("$showSuccess")!;
const $showError = inject<IToastError>("$showError")!;

const password = ref<string>("");
const passwordConf = ref<string>("");
const currentPassword = ref<string>("");
const isCurrentPasswordRequired = ref<boolean>(authMethod === "json");
const hideDotfiles = ref<boolean>(false);
const singleClick = ref<boolean>(false);
const redirectAfterCopyMove = ref<boolean>(false);
const dateFormat = ref<boolean>(false);
const locale = ref<string>("");
const aceEditorTheme = ref<string>("");
const themeChoice = ref<ThemeChoice>(getThemeChoice());

// A choice of this browser, applied as soon as it is made.
const changeTheme = (event: Event) => {
  themeChoice.value = (event.target as HTMLSelectElement).value as ThemeChoice;
  setThemeChoice(themeChoice.value);
};
const mfaPassword = ref<string>("");
const totpSetup = ref<string>("");
const totpTransaction = ref<string>("");
const totpCode = ref<string>("");
const mfaStatus = ref<mfa.MFAStatus>({ totp: false, passkeys: 0 });
const passwordModalOpen = ref<boolean>(false);
const mfaModalOpen = ref<boolean>(false);
const tokensModalOpen = ref<boolean>(false);
const apiTokens = ref<tokensApi.APIToken[]>([]);
const newTokenName = ref<string>("");
const newTokenScopes = ref<string[]>(["read", "write"]);
const newTokenDays = ref<number>(0);
const createdTokenSecret = ref<string>("");
const deletingTokenId = ref<string>("");

const openTokensModal = async () => {
  tokensModalOpen.value = true;
  createdTokenSecret.value = "";
  try {
    apiTokens.value = await tokensApi.listTokens();
  } catch (error) {
    $showError(error instanceof Error ? error : String(error));
  }
};

const closeTokensModal = () => {
  tokensModalOpen.value = false;
  createdTokenSecret.value = "";
  newTokenName.value = "";
  newTokenScopes.value = ["read", "write"];
  newTokenDays.value = 0;
};

const createApiToken = async () => {
  try {
    if (newTokenScopes.value.length === 0) {
      $showError(t("settings.apiTokenScopeRequired"));
      return;
    }
    const res = await tokensApi.createToken(
      newTokenName.value.trim(),
      newTokenScopes.value,
      newTokenDays.value || 0
    );
    createdTokenSecret.value = res.token;
    apiTokens.value = [res.apiToken, ...apiTokens.value];
    newTokenName.value = "";
    $showSuccess(t("settings.apiTokenCreated"));
  } catch (error) {
    $showError(error instanceof Error ? error : String(error));
  }
};

const copyCreatedToken = async () => {
  try {
    await navigator.clipboard.writeText(createdTokenSecret.value);
    $showSuccess(t("success.linkCopied"));
  } catch {
    $showError("Copy failed");
  }
};

const revokeApiToken = async (id: string) => {
  if (deletingTokenId.value === id) return;
  deletingTokenId.value = id;
  try {
    await tokensApi.deleteToken(id);
    apiTokens.value = apiTokens.value.filter((tok) => tok.id !== id);
    $showSuccess(t("settings.apiTokenDeleted"));
  } catch (error) {
    $showError(error instanceof Error ? error : String(error));
  } finally {
    deletingTokenId.value = "";
  }
};

const showMFAError = (error: unknown) => {
  if (error instanceof Error && error.message === "passkey_failed") {
    $showError(t("errors.passkeyFailed"));
    return;
  }
  $showError(error instanceof Error ? error : String(error));
};

const passwordClass = computed(() => {
  const baseClass = "input input--block";

  if (password.value === "" && passwordConf.value === "") {
    return baseClass;
  }

  if (password.value === passwordConf.value) {
    return `${baseClass} input--green`;
  }

  return `${baseClass} input--red`;
});

const syncUserData = () => {
  if (authStore.user === null) return;
  locale.value = authStore.user.locale;
  hideDotfiles.value = authStore.user.hideDotfiles;
  singleClick.value = authStore.user.singleClick;
  redirectAfterCopyMove.value = authStore.user.redirectAfterCopyMove;
  dateFormat.value = authStore.user.dateFormat;
  aceEditorTheme.value = authStore.user.aceEditorTheme;
};

watch(() => authStore.user, syncUserData, { immediate: true });

onMounted(async () => {
  layoutStore.loading = true;
  isCurrentPasswordRequired.value = authMethod === "json";
  syncUserData();
  try {
    mfaStatus.value = await mfa.getStatus();
  } catch (error) {
    showMFAError(error);
  }
  layoutStore.loading = false;
});

const enableTOTP = async () => {
  try {
    const setup = await mfa.beginTOTP(mfaPassword.value);
    totpSetup.value = setup.uri;
    totpTransaction.value = setup.transaction;
  } catch (error) {
    showMFAError(error);
  }
};

const confirmTOTP = async () => {
  try {
    await mfa.confirmTOTP(totpTransaction.value, totpCode.value);
    mfaStatus.value = await mfa.getStatus();
    totpSetup.value = "";
    totpTransaction.value = "";
    totpCode.value = "";
    $showSuccess(t("settings.totpEnabled"));
  } catch (error) {
    showMFAError(error);
  }
};

const addPasskey = async () => {
  try {
    await mfa.enrollPasskey(mfaPassword.value);
    mfaStatus.value = await mfa.getStatus();
    $showSuccess(t("settings.passkeyAdded"));
  } catch (error) {
    showMFAError(error);
  }
};

const closePasswordModal = () => {
  passwordModalOpen.value = false;
  password.value = "";
  passwordConf.value = "";
  currentPassword.value = "";
};

const closeMFAModal = () => {
  mfaModalOpen.value = false;
  mfaPassword.value = "";
  totpSetup.value = "";
  totpTransaction.value = "";
  totpCode.value = "";
};

const updatePassword = async (event: Event) => {
  event.preventDefault();

  if (!password.value) {
    $showError(t("errors.emptyPassword"));
    return;
  }

  if (password.value !== passwordConf.value) {
    $showError(t("login.passwordsDontMatch"));
    return;
  }

  if (isCurrentPasswordRequired.value && !currentPassword.value) {
    $showError(t("errors.enterCurrentPassword"));
    return;
  }

  if (authStore.user === null) {
    return;
  }

  try {
    const data = {
      ...authStore.user,
      id: authStore.user.id,
      password: password.value,
    };
    await api.update(
      data,
      ["password"],
      isCurrentPasswordRequired.value ? currentPassword.value : ""
    );

    // Re-authenticate with new password so the session isn't invalidated
    try {
      await auth.login(authStore.user.username, password.value, "");
      authStore.updateUser(data);
      $showSuccess(t("settings.passwordUpdated"));
    } catch {
      $showSuccess(t("settings.passwordUpdated"));
      auth.logout();
    }
    closePasswordModal();
  } catch (e: any) {
    if (e instanceof Error) {
      const match = e.message.match(/minimum length is (\d+)/);
      if (match) {
        $showError(t("login.passwordTooShort", { min: match[1] }));
      } else if (e.message.includes("current password is incorrect")) {
        $showError(t("errors.currentPasswordIncorrect"));
      } else {
        $showError(e);
      }
    } else {
      $showError(e);
    }
  } finally {
    password.value = "";
    passwordConf.value = "";
    currentPassword.value = "";
  }
};
const updateSettings = async (event: Event) => {
  event.preventDefault();

  try {
    if (authStore.user === null) throw new Error("User is not set!");

    const data = {
      ...authStore.user,
      id: authStore.user.id,
      locale: locale.value,
      hideDotfiles: hideDotfiles.value,
      singleClick: singleClick.value,
      redirectAfterCopyMove: redirectAfterCopyMove.value,
      dateFormat: dateFormat.value,
      aceEditorTheme: aceEditorTheme.value,
    };

    await api.update(data, [
      "locale",
      "hideDotfiles",
      "singleClick",
      "redirectAfterCopyMove",
      "dateFormat",
      "aceEditorTheme",
    ]);
    authStore.updateUser(data);
    $showSuccess(t("settings.settingsUpdated"));
  } catch (err) {
    if (err instanceof Error) {
      $showError(err);
    }
  }
};
</script>

<style scoped>
.profile-security-column {
  align-items: flex-start;
}

.profile-security-actions {
  overflow: hidden;
  padding: 0.25rem 0;
  align-self: flex-start;
  height: auto;
}

.security-action-list {
  display: flex;
  flex-direction: column;
}

.security-action-row {
  display: flex;
  align-items: center;
  gap: 1rem;
  width: 100%;
  padding: 1rem 1.25rem;
  border-top: 1px solid var(--borderPrimary);
}

.security-action-row:first-child {
  border-top: 0;
}

.security-action-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2.5rem;
  height: 2.5rem;
  flex-shrink: 0;
  border-radius: var(--radius-md);
  background: var(--primary-gradient);
  color: #ffffff;
  box-shadow: var(--shadow-sm);
}

.security-action-icon .material-icons {
  font-size: 1.25rem;
}

.security-action-body {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  min-width: 0;
  flex: 1;
}

.security-action-title {
  font-size: 0.98rem;
  font-weight: 600;
  color: var(--textSecondary);
}

.security-action-desc {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem;
  font-size: 0.84rem;
  line-height: 1.35;
  color: var(--textPrimary);
}

.security-badge {
  display: inline-block;
  padding: 0.1rem 0.5rem;
  border-radius: var(--radius-full);
  background: var(--primary-light);
  color: var(--primary);
  font-size: 0.78rem;
  font-weight: 500;
}

.security-action-btn {
  flex-shrink: 0;
  font-size: 0.85rem;
  padding: 0.5em 1em;
}

@media (max-width: 600px) {
  .security-action-row {
    flex-wrap: wrap;
  }

  .security-action-btn {
    width: 100%;
  }
}

.profile-modal {
  overflow: auto;
}

.mfa-setup-uri {
  overflow-wrap: anywhere;
  word-break: break-word;
}

.api-token-form {
  display: flex;
  flex-direction: column;
  gap: 0.6rem;
  margin-bottom: 1rem;
}

.api-token-scopes {
  display: flex;
  gap: 1rem;
  align-items: center;
}

.api-token-secret {
  padding: 0.75rem;
  border: 1px solid var(--borderPrimary);
  border-radius: 8px;
  margin-bottom: 1rem;
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.api-token-list {
  list-style: none;
  padding: 0;
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.api-token-item {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 0.5rem;
  padding: 0.5rem 0;
  border-top: 1px solid var(--borderPrimary);
}

.api-token-meta {
  font-size: 0.85em;
  opacity: 0.8;
}

.api-token-expiry-label {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  font-size: 0.9em;
}
</style>
