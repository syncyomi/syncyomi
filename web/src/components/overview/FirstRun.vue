<template>
  <div class="flex w-full max-w-190 flex-col gap-6">
    <section
      :aria-labelledby="setupId"
      class="flex flex-col rounded-lg border border-border bg-card text-card-foreground"
    >
      <div class="flex flex-col gap-2.5 px-4 py-4 sm:px-5">
        <div class="flex flex-wrap items-baseline gap-x-4 gap-y-1">
          <h2 :id="setupId" class="flex-[1_1_200px] text-base font-semibold">Get set up</h2>
          <span class="text-[13px] text-muted-foreground">{{ doneCount }} of 3 done</span>
        </div>
        <progress
          aria-label="Setup progress"
          class="h-1 w-full appearance-none overflow-hidden rounded-full bg-secondary [&::-moz-progress-bar]:bg-link [&::-webkit-progress-bar]:bg-secondary [&::-webkit-progress-value]:bg-link"
          max="3"
          :value="doneCount"
        />
      </div>

      <ol>
        <li :class="STEP_CLASS">
          <span :class="DONE_MARK"><CheckIcon aria-hidden="true" class="size-4" /></span>
          <div :class="TEXT_CLASS">
            <span class="font-medium">Create your account<span class="sr-only"> (done)</span></span>
            <span class="text-[13px] text-muted-foreground">Signed in as {{ authStore.loggedInUser }}.</span>
          </div>
        </li>

        <li v-if="connectKey" :class="STEP_CLASS">
          <span :class="DONE_MARK"><CheckIcon aria-hidden="true" class="size-4" /></span>
          <div :class="TEXT_CLASS">
            <span class="font-medium">Create an API key<span class="sr-only"> (done)</span></span>
            <span class="text-[13px] break-words text-muted-foreground">You have the key "{{ connectKey.name }}".</span>
          </div>
        </li>
        <li v-else :class="STEP_CLASS">
          <span aria-hidden="true" :class="cn(NUMBER_MARK, CURRENT_MARK)">2</span>
          <div :class="TEXT_CLASS">
            <span class="font-medium">Create an API key</span>
            <span class="text-[13px] text-muted-foreground">A key is one library. Devices that share it stay the same.</span>
          </div>
          <NewKeyDialog trigger-label="Create a key" />
        </li>

        <li :class="STEP_CLASS">
          <span aria-hidden="true" :class="cn(NUMBER_MARK, connectKey ? CURRENT_MARK : WAITING_MARK)">3</span>
          <div :class="TEXT_CLASS">
            <span :class="cn('font-medium', !connectKey && 'text-muted-foreground')">Connect your first device</span>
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
      <ul class="grid grid-cols-[repeat(auto-fit,minmax(220px,1fr))] gap-3">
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
        <li>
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
import { CheckIcon } from "@lucide/vue";
import { cn } from "@/lib/utils";
import { focusElement } from "@/lib/focus";
import { capabilitiesQuery, passkeysQuery } from "@/api/passkeyQueries";
import { notificationsQuery } from "@/api/notificationQueries";
import { useAuthStore } from "@/store/auth/authStore";
import { passkeysAvailable } from "@/utils/passkeys";
import { Button } from "@/components/ui/button";
import NewKeyDialog from "@/components/keys/NewKeyDialog.vue";
import ExternalLink from "@/components/common/ExternalLink.vue";

const REVERSE_PROXY_GUIDE = "https://github.com/SyncYomi/SyncYomi#configuration-for-reverse-proxy-users";
const STEP_CLASS = "flex flex-wrap items-center gap-x-3.5 gap-y-3 border-t border-border px-4 py-3.5 sm:px-5";
const TEXT_CLASS = "flex min-w-0 flex-[1_1_220px] flex-col";
const NUMBER_MARK =
  "inline-flex size-7 shrink-0 items-center justify-center rounded-full text-[13px] font-semibold";
const CURRENT_MARK = "bg-primary text-primary-foreground";
const WAITING_MARK = "bg-secondary text-muted-foreground";
const DONE_MARK =
  "inline-flex size-7 shrink-0 items-center justify-center rounded-full bg-green-100 text-green-800 dark:bg-[#0F2A1A] dark:text-green-300";
const CARD_LINK =
  "flex h-full min-h-18 flex-col gap-0.5 rounded-lg border border-border bg-card px-4 py-3.5 text-card-foreground transition-colors duration-150 hover:bg-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring";

const props = defineProps<{ connectKey: APIKey | null }>();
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

const doneCount = computed(() => (props.connectKey ? 2 : 1));
const suggestPasskey = computed(
  () => passkeysAvailable() && passkeys.isSuccess.value && (passkeys.data.value?.length ?? 0) === 0,
);
const suggestNotifications = computed(
  () => notifications.isSuccess.value && (notifications.data.value?.length ?? 0) === 0,
);

const startConnecting = (event: MouseEvent) => {
  if (!props.connectKey) return;
  emit("connect", props.connectKey, event.currentTarget instanceof Element ? event.currentTarget : null);
};

watch(
  () => props.connectKey,
  async (current, previous) => {
    if (!current || previous) return;
    await nextTick();
    const active = document.activeElement;
    if (active === null || active === document.body) focusElement(connectButton.value?.$el);
  },
);
</script>
