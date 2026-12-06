<template>
  <section :aria-labelledby="headingId">
    <Card class="gap-0 py-0">
      <CardHeader class="flex flex-wrap items-center gap-3 px-4 pt-4 pb-3 sm:px-5">
        <div class="min-w-0 flex-[1_1_280px]">
          <h2 :id="headingId" ref="heading" class="text-base font-semibold outline-none" tabindex="-1">
            Passkeys
          </h2>
          <CardDescription class="mt-0.5 text-[13px]">
            Sign in with your fingerprint, face or security key instead of the password. The password
            keeps working.
          </CardDescription>
        </div>
        <CardAction v-if="canAdd" class="self-center">
          <Button ref="addButton" class="min-h-11 px-3.5" variant="outline" @click="openAdd">
            Add a passkey
          </Button>
        </CardAction>
      </CardHeader>

      <CardContent class="flex flex-col gap-3 border-t px-4 py-3 sm:px-5">
        <Alert v-if="loadFailed">
          <AlertTitle class="line-clamp-none">{{ TEXT.loadFailed }}</AlertTitle>
          <AlertDescription class="mt-2">
            <Button class="min-h-11 px-4" variant="outline" @click="retryLoad">Try again</Button>
          </AlertDescription>
        </Alert>

        <p v-else-if="serverOff" class="text-sm text-muted-foreground">
          Passkeys are off on this server. Set <code class="font-mono">webauthnOrigin</code> in
          <code class="font-mono">config.toml</code> to the https domain name you use to open SyncYomi
          and restart to turn them on. An IP address or a plain http address (other than localhost)
          cannot be used for passkeys and is ignored.
        </p>

        <template v-else-if="capabilities.isSuccess.value">
          <p v-if="!browserSupported" class="text-sm text-muted-foreground">
            Adding a passkey needs a secure address. Open SyncYomi through its https address (or
            localhost) to add one.
          </p>
          <p v-else-if="atLimit" class="text-sm text-muted-foreground">
            You have reached the limit of {{ MAX_PASSKEYS }} passkeys. Remove one to add another.
          </p>

          <div v-if="listing.isLoading.value" aria-busy="true" class="flex flex-col gap-3">
            <span class="sr-only">Loading passkeys</span>
            <Skeleton class="h-10 w-full" />
          </div>
          <p v-else-if="!passkeys.length" class="text-muted-foreground">No passkeys yet.</p>
          <ul v-else class="-my-3">
            <Item
              v-for="passkey in passkeys"
              :key="passkey.id"
              as="li"
              class="gap-x-4 gap-y-1 rounded-none border-x-0 border-t-0 px-0 py-3 last:border-b-0"
              variant="outline"
            >
              <ItemContent class="min-w-0 basis-60 gap-0">
                <ItemTitle class="block w-full wrap-anywhere">{{ passkey.name }}</ItemTitle>
                <ItemDescription class="line-clamp-none text-[13px]">{{ usage(passkey) }}</ItemDescription>
              </ItemContent>
              <ItemActions>
                <Button
                  :ref="(button) => rememberRemove(passkey.id, button)"
                  :aria-label="`Remove passkey ${passkey.name}`"
                  class="min-h-11 px-3 text-destructive"
                  variant="ghost"
                  @click="askToRemove(passkey, $event)"
                >
                  Remove
                </Button>
              </ItemActions>
            </Item>
          </ul>
        </template>

        <p :class="notice ? 'text-sm text-green-700 dark:text-green-300' : 'sr-only'" role="status">{{ notice }}</p>
        <Alert v-if="problem" variant="destructive">
          <AlertDescription>{{ problem }}</AlertDescription>
        </Alert>
      </CardContent>
    </Card>

    <AddPasskeyDialog
      v-model:open="addOpen"
      @added="notice = TEXT.added"
      @close-auto-focus="focusAfterAdd"
    />

    <ConfirmDialog
      v-model:open="confirmOpen"
      confirm-label="Remove passkey"
      :description="`${target?.name ?? 'This passkey'} will no longer sign you in. You can add it again later.`"
      pending-label="Removing…"
      :pending="removal.isPending.value"
      :title="`Remove ${target?.name ?? 'this passkey'}?`"
      @close-auto-focus="restoreFocus"
      @confirm="target && removal.mutate(target.id)"
    />
  </section>
</template>

<script lang="ts" setup>
import {
  computed,
  nextTick,
  ref,
  useId,
  useTemplateRef,
  watch,
  type ComponentPublicInstance,
} from "vue";
import { useMutation, useQuery, useQueryClient } from "@tanstack/vue-query";
import { format } from "date-fns";
import { APIClient } from "@/api/APIClient";
import { PASSKEYS_KEY, capabilitiesQuery, passkeysQuery } from "@/api/passkeyQueries";
import { MAX_PASSKEYS } from "@/domain/passkeyPolicy";
import { focusElement } from "@/lib/focus";
import { passkeysAvailable } from "@/utils/passkeys";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader } from "@/components/ui/card";
import { Item, ItemActions, ItemContent, ItemDescription, ItemTitle } from "@/components/ui/item";
import { Skeleton } from "@/components/ui/skeleton";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import AddPasskeyDialog from "./AddPasskeyDialog.vue";
import { settingsErrorMessage } from "./settingsError";

const TEXT = {
  added: "Passkey added.",
  removed: "Passkey removed.",
  removeFailed: "Could not remove the passkey. Try again.",
  loadFailed: "Could not load your passkeys.",
};

const DATE_FORMAT = "d MMMM yyyy";

const headingId = useId();
const queryClient = useQueryClient();
const browserSupported = passkeysAvailable();

const heading = useTemplateRef<HTMLElement>("heading");
const addButton = useTemplateRef<InstanceType<typeof Button>>("addButton");
const removeButtons = new Map<number, Element>();

const capabilities = useQuery(capabilitiesQuery);
const serverOff = computed(() => capabilities.isSuccess.value && !capabilities.data.value?.passkeys);
const loadFailed = computed(() => capabilities.isError.value || listing.isError.value);
const listing = useQuery({
  ...passkeysQuery,
  enabled: computed(() => capabilities.data.value?.passkeys === true),
});
const passkeys = computed(() => listing.data.value ?? []);
const atLimit = computed(() => passkeys.value.length >= MAX_PASSKEYS);
const canAdd = computed(() => browserSupported && !atLimit.value && listing.isSuccess.value);

const notice = ref("");
const problem = ref("");
const addOpen = ref(false);
const confirmOpen = ref(false);
const target = ref<Passkey | null>(null);
let returnTo: Element | null = null;
let removedAt: number | null = null;

const usage = (passkey: Passkey) => {
  const added = `Added ${format(new Date(passkey.created_at), DATE_FORMAT)}`;
  const used = passkey.last_used_at
    ? `last used ${format(new Date(passkey.last_used_at), DATE_FORMAT)}`
    : "never used";
  return `${added} · ${used}`;
};

const refreshList = () => queryClient.invalidateQueries({ queryKey: PASSKEYS_KEY });

const retryLoad = () => {
  if (capabilities.isError.value) void capabilities.refetch();
  else void listing.refetch();
};

const focusAddOrHeading = () => focusElement(addButton.value?.$el) || focusElement(heading.value);

const focusAfterAdd = async (event: Event) => {
  event.preventDefault();
  await nextTick();
  focusAddOrHeading();
};

const openAdd = () => {
  notice.value = "";
  problem.value = "";
  addOpen.value = true;
};

const rememberRemove = (id: number, button: Element | ComponentPublicInstance | null) => {
  const element = button && "$el" in button ? button.$el : button;
  if (element instanceof Element) removeButtons.set(id, element);
  else removeButtons.delete(id);
};

const askToRemove = (passkey: Passkey, event: MouseEvent) => {
  notice.value = "";
  problem.value = "";
  target.value = passkey;
  returnTo = event.currentTarget instanceof Element ? event.currentTarget : null;
  confirmOpen.value = true;
};

const restoreFocus = (event: Event) => {
  event.preventDefault();
  focusElement(returnTo);
};

const removal = useMutation({
  mutationFn: (id: number) => APIClient.passkeys.delete(id),
  onSuccess: (_result, id) => {
    removedAt = passkeys.value.findIndex((passkey) => passkey.id === id);
    notice.value = TEXT.removed;
  },
  onError: (error) => {
    problem.value = settingsErrorMessage(error, TEXT.removeFailed);
  },
  onSettled: async () => {
    confirmOpen.value = false;
    await refreshList();
  },
});

watch(passkeys, async (list) => {
  if (removedAt === null) return;
  const index = removedAt;
  removedAt = null;
  await nextTick();
  const next = list[Math.min(index, list.length - 1)];
  if (next && focusElement(removeButtons.get(next.id))) return;
  focusAddOrHeading();
});
</script>
