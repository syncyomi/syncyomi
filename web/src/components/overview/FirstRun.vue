<template>
  <div class="flex w-full max-w-190 flex-col gap-6">
    <section :aria-labelledby="setupId">
      <Card class="gap-0 py-0">
        <CardHeader class="gap-2.5 px-4 py-4 sm:px-5">
          <div class="flex flex-wrap items-baseline gap-x-4 gap-y-1">
            <h2 :id="setupId" class="flex-[1_1_12.5rem] text-base font-semibold">Get set up</h2>
            <span class="text-[0.8125rem] text-muted-foreground">{{ progress.text }}</span>
          </div>
          <Progress
            class="bg-secondary [&>[data-slot=progress-indicator]]:bg-link"
            :get-value-label="() => 'Setup progress'"
            :get-value-text="() => progress.text"
            :model-value="(progress.done / SETUP_STEPS) * 100"
          />
        </CardHeader>

        <ol role="list">
          <Item as="li" :class="STEP_CLASS" variant="outline">
            <ItemMedia><StepNumber state="done" :step="1" /></ItemMedia>
            <ItemContent :class="TEXT_CLASS">
              <ItemTitle>Create your account<span class="sr-only">, done</span></ItemTitle>
              <ItemDescription :class="HINT_CLASS">Signed in as {{ authStore.loggedInUser }}.</ItemDescription>
            </ItemContent>
          </Item>

          <Item v-if="connectKey" as="li" :class="STEP_CLASS" variant="outline">
            <ItemMedia><StepNumber state="done" :step="2" /></ItemMedia>
            <ItemContent :class="TEXT_CLASS">
              <ItemTitle>Create an API key<span class="sr-only">, done</span></ItemTitle>
              <ItemDescription :class="HINT_CLASS">Created "{{ connectKey.name }}".</ItemDescription>
            </ItemContent>
          </Item>
          <Item v-else as="li" :class="STEP_CLASS" variant="outline">
            <ItemMedia><StepNumber state="current" :step="2" /></ItemMedia>
            <ItemContent :class="TEXT_CLASS">
              <ItemTitle>Create an API key<span class="sr-only">, next</span></ItemTitle>
              <ItemDescription :class="HINT_CLASS"> Devices with the same key share one library. </ItemDescription>
            </ItemContent>
            <ItemActions><NewKeyDialog trigger-label="Create key" /></ItemActions>
          </Item>

          <Item as="li" :class="STEP_CLASS" variant="outline">
            <ItemMedia><StepNumber :state="connectKey ? 'current' : 'upcoming'" :step="3" /></ItemMedia>
            <ItemContent :class="TEXT_CLASS">
              <ItemTitle :class="!connectKey && 'text-muted-foreground'"
                >Connect your first device<span class="sr-only">{{
                  connectKey ? ", next" : ", not yet"
                }}</span></ItemTitle
              >
              <ItemDescription :class="HINT_CLASS">
                {{ connectKey ? "Scan the QR code in the app." : "Available after you create a key." }}
              </ItemDescription>
            </ItemContent>
            <ItemActions v-if="connectKey">
              <Button ref="connectButton" class="min-h-11" type="button" @click="startConnecting">
                Connect device
              </Button>
            </ItemActions>
          </Item>
        </ol>
      </Card>
    </section>

    <section :aria-labelledby="laterId" class="flex flex-col gap-3">
      <h2 :id="laterId" class="text-[0.9375rem] font-semibold">Recommended</h2>
      <ul class="grid grid-cols-[repeat(auto-fit,minmax(13.75rem,1fr))] gap-3" role="list">
        <li v-if="suggestPasskey">
          <Item as-child :class="CARD_LINK" variant="outline">
            <RouterLink :to="{ name: 'Settings' }">
              <span class="font-semibold">Add passkey</span>
              <span class="text-[0.8125rem] text-muted-foreground">Sign in without your password.</span>
            </RouterLink>
          </Item>
        </li>
        <li v-if="suggestNotifications">
          <Item as-child :class="CARD_LINK" variant="outline">
            <RouterLink :to="{ name: 'Notifications' }">
              <span class="font-semibold">Set up notifications</span>
              <span class="text-[0.8125rem] text-muted-foreground">Get a message when a sync fails.</span>
            </RouterLink>
          </Item>
        </li>
        <li v-if="suggestProxyGuide">
          <Item as-child :class="CARD_LINK" variant="outline">
            <ExternalLink :href="REVERSE_PROXY_GUIDE">
              <span class="font-semibold">Use a reverse proxy</span>
              <span class="text-[0.8125rem] text-muted-foreground">Reach the server from outside your network.</span>
            </ExternalLink>
          </Item>
        </li>
      </ul>
    </section>
  </div>
</template>

<script lang="ts" setup>
import { computed, nextTick, useId, useTemplateRef, watch } from "vue";
import { RouterLink } from "vue-router";
import { useQuery } from "@tanstack/vue-query";
import { focusElement } from "@/lib/focus";
import { capabilitiesQuery, passkeysQuery } from "@/api/passkeyQueries";
import { notificationsQuery } from "@/api/notificationQueries";
import { useAuthStore } from "@/store/auth/authStore";
import { passkeysAvailable } from "@/utils/passkeys";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Item, ItemActions, ItemContent, ItemDescription, ItemMedia, ItemTitle } from "@/components/ui/item";
import { Progress } from "@/components/ui/progress";
import NewKeyDialog from "@/components/keys/NewKeyDialog.vue";
import ExternalLink from "@/components/common/ExternalLink.vue";
import StepNumber from "@/components/common/StepNumber.vue";
import { SETUP_STEPS, setupProgress, type FirstRunStage } from "./overviewModel";

const REVERSE_PROXY_GUIDE = "https://github.com/SyncYomi/SyncYomi#configuration-for-reverse-proxy-users";
const STEP_CLASS = "gap-x-3.5 gap-y-3 rounded-none border-x-0 border-b-0 px-4 py-3.5 sm:px-5";
const TEXT_CLASS = "min-w-0 flex-[1_1_13.75rem] gap-0";
const HINT_CLASS = "line-clamp-none text-[0.8125rem] text-pretty break-words";
const CARD_LINK = "h-full min-h-18 flex-col items-start gap-0.5 rounded-lg bg-card px-4 py-3.5 hover:bg-accent";

const props = defineProps<{ stage: FirstRunStage }>();
const emit = defineEmits<{
  connect: [apiKey: APIKey, trigger: Element | null];
}>();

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

watch(connectKey, async (current, previous) => {
  if (!current || previous) return;
  await nextTick();
  const active = document.activeElement;
  if (active === null || active === document.body) focusElement(connectButton.value?.$el);
});
</script>
