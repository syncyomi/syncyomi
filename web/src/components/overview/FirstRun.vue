<template>
  <div class="flex w-full max-w-190 flex-col gap-6">
    <section
      :aria-labelledby="setupId"
      class="flex flex-col rounded-lg border border-border bg-card text-card-foreground"
    >
      <div class="flex flex-col gap-2.5 px-4 py-4 sm:px-5">
        <div class="flex flex-wrap items-baseline gap-x-4 gap-y-1">
          <h2 :id="setupId" class="flex-[1_1_200px] text-base font-semibold">Get set up</h2>
          <span class="text-[13px] text-muted-foreground">{{ progress.text }}</span>
        </div>
        <progress
          aria-label="Setup progress"
          :aria-valuetext="progress.text"
          class="h-1 w-full appearance-none overflow-hidden rounded-full bg-secondary [&::-moz-progress-bar]:bg-link [&::-webkit-progress-bar]:bg-secondary [&::-webkit-progress-value]:bg-link"
          :max="SETUP_STEPS"
          :value="progress.done"
        />
      </div>

      <ol role="list">
        <li :class="STEP_CLASS">
          <StepNumber state="done" :step="1" />
          <div :class="TEXT_CLASS">
            <span class="font-medium">Create your account<span class="sr-only">, done</span></span>
            <span class="text-[13px] text-muted-foreground">Signed in as {{ authStore.loggedInUser }}.</span>
          </div>
        </li>

        <li v-if="connectKey" :class="STEP_CLASS">
          <StepNumber state="done" :step="2" />
          <div :class="TEXT_CLASS">
            <span class="font-medium">Create an API key<span class="sr-only">, done</span></span>
            <span class="text-[13px] break-words text-muted-foreground">You have the key "{{ connectKey.name }}".</span>
          </div>
        </li>
        <li v-else :class="STEP_CLASS">
          <StepNumber state="current" :step="2" />
          <div :class="TEXT_CLASS">
            <span class="font-medium">Create an API key<span class="sr-only">, next</span></span>
            <span class="text-[13px] text-muted-foreground">A key is one library. Devices that share it stay the same.</span>
          </div>
          <NewKeyDialog trigger-label="Create a key" />
        </li>

        <li :class="STEP_CLASS">
          <StepNumber :state="connectKey ? 'current' : 'upcoming'" :step="3" />
          <div :class="TEXT_CLASS">
            <span :class="cn('font-medium', !connectKey && 'text-muted-foreground')"
              >Connect your first device<span class="sr-only">{{ connectKey ? ", next" : ", not yet" }}</span></span
            >
            <span class="text-[13px] text-muted-foreground">
              {{ connectKey ? "Scan a QR code in the app, or type the address and key." : "Scan a QR code in the app. Available once you have a key." }}
            </span>
          </div>
          <Button
            v-if="connectKey"
            ref="connectButton"
            class="min-h-11 px-4"
            type="button"
            @click="startConnecting"
          >
            Connect a device
          </Button>
        </li>
      </ol>
    </section>

    <section :aria-labelledby="laterId" class="flex flex-col gap-3">
      <h2 :id="laterId" class="text-[15px] font-semibold">Worth doing later</h2>
      <ul class="grid grid-cols-[repeat(auto-fit,minmax(220px,1fr))] gap-3" role="list">
        <li v-if="suggestPasskey">
          <RouterLink :class="CARD_LINK" :to="{ name: 'Settings' }">
            <span class="font-semibold">Add a passkey</span>
            <span class="text-[13px] text-muted-foreground">Sign in with a fingerprint instead of the password.</span>
          </RouterLink>
        </li>
        <li v-if="suggestNotifications">
          <RouterLink :class="CARD_LINK" :to="{ name: 'Notifications' }">
            <span class="font-semibold">Get told when a sync fails</span>
            <span class="text-[13px] text-muted-foreground">Discord, Telegram, ntfy or a webhook.</span>
          </RouterLink>
        </li>
        <li v-if="suggestProxyGuide">
          <ExternalLink :class="CARD_LINK" :href="REVERSE_PROXY_GUIDE">
            <span class="font-semibold">Reach it from outside home</span>
            <span class="text-[13px] text-muted-foreground">The guide to putting it behind a reverse proxy.</span>
          </ExternalLink>
        </li>
      </ul>
    </section>
  </div>
</template>

<script lang="ts" setup>
import { computed, nextTick, useId, useTemplateRef, watch } from "vue";
import { RouterLink } from "vue-router";
import { useQuery } from "@tanstack/vue-query";
import { cn } from "@/lib/utils";
import { focusElement } from "@/lib/focus";
import { capabilitiesQuery, passkeysQuery } from "@/api/passkeyQueries";
import { notificationsQuery } from "@/api/notificationQueries";
import { useAuthStore } from "@/store/auth/authStore";
import { passkeysAvailable } from "@/utils/passkeys";
import { Button } from "@/components/ui/button";
import NewKeyDialog from "@/components/keys/NewKeyDialog.vue";
import ExternalLink from "@/components/common/ExternalLink.vue";
import StepNumber from "@/components/common/StepNumber.vue";
import { SETUP_STEPS, setupProgress, type FirstRunStage } from "./overviewModel";

const REVERSE_PROXY_GUIDE = "https://github.com/SyncYomi/SyncYomi#configuration-for-reverse-proxy-users";
const STEP_CLASS = "flex flex-wrap items-center gap-x-3.5 gap-y-3 border-t border-border px-4 py-3.5 sm:px-5";
const TEXT_CLASS = "flex min-w-0 flex-[1_1_220px] flex-col";
const CARD_LINK =
  "flex h-full min-h-18 flex-col gap-0.5 rounded-lg border border-border bg-card px-4 py-3.5 text-card-foreground transition-colors duration-150 hover:bg-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring";

const props = defineProps<{ stage: FirstRunStage }>();
const emit = defineEmits<{ connect: [apiKey: APIKey, trigger: Element | null] }>();

const setupId = useId();
const laterId = useId();
const authStore = useAuthStore();
const connectButton = useTemplateRef<InstanceType<typeof Button>>("connectButton");

const capabilities = useQuery(capabilitiesQuery);
const passkeys = useQuery({
  ...passkeysQuery,
  enabled: computed(() => capabilities.data.value?.passkeys === true),
});
const notifications = useQuery(notificationsQuery);

const connectKey = computed(() => (props.stage.kind === "connect-device" ? props.stage.apiKey : null));
const progress = computed(() => setupProgress(props.stage));
const suggestProxyGuide = window.location.protocol !== "https:";
const suggestPasskey = computed(
  () => passkeysAvailable() && passkeys.isSuccess.value && (passkeys.data.value?.length ?? 0) === 0,
);
const suggestNotifications = computed(
  () => notifications.isSuccess.value && (notifications.data.value?.length ?? 0) === 0,
);

const startConnecting = (event: MouseEvent) => {
  if (!connectKey.value) return;
  emit("connect", connectKey.value, event.currentTarget instanceof Element ? event.currentTarget : null);
};

watch(
  connectKey,
  async (current, previous) => {
    if (!current || previous) return;
    await nextTick();
    const active = document.activeElement;
    if (active === null || active === document.body) focusElement(connectButton.value?.$el);
  },
);
</script>
