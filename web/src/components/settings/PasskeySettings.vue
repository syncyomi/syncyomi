<template>
  <section
    :aria-labelledby="headingId"
    class="flex flex-col rounded-lg border border-border bg-card text-card-foreground"
  >
    <div class="flex flex-wrap items-center gap-3 px-4 pt-4 pb-3 sm:px-5">
      <div class="min-w-0 flex-[1_1_280px]">
        <h2 :id="headingId" ref="heading" class="text-base font-semibold outline-none" tabindex="-1">
          Passkeys
        </h2>
        <p class="mt-0.5 text-[13px] text-muted-foreground">
          Sign in with your fingerprint, face or security key instead of the password. The password
          keeps working.
        </p>
      </div>
      <Button v-if="canAdd" ref="addButton" class="min-h-11 px-3.5" variant="outline" @click="openAdd">
        Add a passkey
      </Button>
    </div>

    <div class="flex flex-col gap-3 border-t border-border px-4 py-3 sm:px-5">
      <p v-if="loadFailed" class="text-sm text-destructive">{{ TEXT.loadFailed }}</p>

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
        <p v-else-if="listing.isError.value" class="text-sm text-destructive">{{ TEXT.loadFailed }}</p>
        <p v-else-if="!passkeys.length" class="text-muted-foreground">No passkeys yet.</p>
        <ul v-else class="-my-3 divide-y divide-border">
          <li
            v-for="passkey in passkeys"
            :key="passkey.id"
            class="flex flex-wrap items-center gap-x-4 gap-y-1 py-3"
          >
            <span class="flex min-w-0 flex-[1_1_240px] flex-col">
              <span class="font-medium break-words">{{ passkey.name }}</span>
              <span class="text-[13px] text-muted-foreground">{{ usage(passkey) }}</span>
            </span>
            <Button
              :ref="(button) => rememberRemove(passkey.id, button)"
              :aria-label="`Remove passkey ${passkey.name}`"
              class="min-h-11 px-3 text-destructive"
              variant="ghost"
              @click="askToRemove(passkey, $event)"
            >
              Remove
            </Button>
          </li>
        </ul>
      </template>

      <p class="text-sm text-green-700 dark:text-green-300" role="status">{{ notice }}</p>
      <p v-if="problem" class="text-sm text-destructive" role="alert">{{ problem }}</p>
    </div>

    <Dialog v-model:open="addOpen">
      <DialogContent class="sm:max-w-md">
        <form class="grid gap-4" novalidate @submit.prevent="submit">
          <DialogHeader>
            <DialogTitle>Add a passkey</DialogTitle>
            <DialogDescription>
              Name it after the device or key, then confirm with your password. Your browser asks
              you to create the passkey next.
            </DialogDescription>
          </DialogHeader>
          <input
            aria-hidden="true"
            autocomplete="username"
            class="sr-only"
            readonly
            tabindex="-1"
            type="text"
            :value="username"
          />
          <div class="grid gap-1.5">
            <Label :for="nameId">Passkey name</Label>
            <Input
              :id="nameId"
              ref="nameInput"
              v-model="name"
              :aria-describedby="nameError ? nameErrorId : undefined"
              :aria-invalid="nameError ? 'true' : undefined"
              autocomplete="off"
              class="h-11"
              name="passkey-name"
              placeholder="For example, Work laptop"
            />
            <p v-if="nameError" :id="nameErrorId" class="text-sm text-destructive">{{ nameError }}</p>
          </div>
          <div class="grid gap-1.5">
            <Label :for="passwordId">Password to confirm</Label>
            <SecretInput
              :id="passwordId"
              ref="passwordInput"
              v-model="password"
              :aria-describedby="[passwordHintId, passwordError ? passwordErrorId : ''].filter(Boolean).join(' ')"
              :aria-invalid="passwordError ? 'true' : undefined"
              autocomplete="current-password"
              :monospace="false"
              noun="password"
            />
            <span :id="passwordHintId" class="text-[13px] text-muted-foreground">
              Your password confirms that it is you adding the passkey.
            </span>
            <p v-if="passwordError" :id="passwordErrorId" class="text-sm text-destructive">
              {{ passwordError }}
            </p>
          </div>
          <p v-if="addProblem" class="text-sm text-destructive" role="alert">{{ addProblem }}</p>
          <DialogFooter>
            <DialogClose as-child>
              <Button class="min-h-11" type="button" variant="outline">Cancel</Button>
            </DialogClose>
            <Button
              :aria-disabled="adding.isPending.value ? 'true' : undefined"
              class="min-h-11 aria-disabled:opacity-60"
              type="submit"
            >
              Add passkey
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>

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
import { MAX_PASSKEYS, MAX_PASSKEY_NAME_LENGTH, passkeyNameLength } from "@/domain/passkeyPolicy";
import { focusElement } from "@/lib/focus";
import { useAuthStore } from "@/store/auth/authStore";
import { addPasskey, passkeysAvailable } from "@/utils/passkeys";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import ConfirmDialog from "@/components/common/ConfirmDialog.vue";
import SecretInput from "@/components/common/SecretInput.vue";
import { settingsErrorMessage } from "./settingsError";

const TEXT = {
  added: "Passkey added.",
  removed: "Passkey removed.",
  addFailed: "Could not add the passkey. Try again.",
  removeFailed: "Could not remove the passkey. Try again.",
  loadFailed: "Could not load your passkeys. Reload the page to try again.",
};

const DATE_FORMAT = "d MMMM yyyy";

const headingId = useId();
const nameId = useId();
const nameErrorId = useId();
const passwordId = useId();
const passwordHintId = useId();
const passwordErrorId = useId();
const queryClient = useQueryClient();
const browserSupported = passkeysAvailable();
const authStore = useAuthStore();
const username = computed(() => authStore.loggedInUser);

const heading = useTemplateRef<HTMLElement>("heading");
const addButton = useTemplateRef<InstanceType<typeof Button>>("addButton");
const nameInput = useTemplateRef<InstanceType<typeof Input>>("nameInput");
const passwordInput = useTemplateRef<InstanceType<typeof SecretInput>>("passwordInput");
const removeButtons = new Map<number, Element>();

const capabilities = useQuery(capabilitiesQuery);
const serverOff = computed(() => capabilities.isSuccess.value && !capabilities.data.value?.passkeys);
const loadFailed = computed(() => capabilities.isError.value);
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
const addProblem = ref("");
const name = ref("");
const password = ref("");
const attempted = ref(false);
const confirmOpen = ref(false);
const target = ref<Passkey | null>(null);
let returnTo: Element | null = null;
let removedAt: number | null = null;

const nameError = computed(() => {
  if (!attempted.value) return "";
  if (!name.value.trim()) return "Enter a name for the passkey.";
  return passkeyNameLength(name.value) > MAX_PASSKEY_NAME_LENGTH
    ? `Use at most ${MAX_PASSKEY_NAME_LENGTH} characters.`
    : "";
});
const passwordError = computed(() => (attempted.value && !password.value ? "Enter your password." : ""));

const usage = (passkey: Passkey) => {
  const added = `Added ${format(new Date(passkey.created_at), DATE_FORMAT)}`;
  const used = passkey.last_used_at
    ? `last used ${format(new Date(passkey.last_used_at), DATE_FORMAT)}`
    : "never used";
  return `${added} · ${used}`;
};

const refreshList = () => queryClient.invalidateQueries({ queryKey: PASSKEYS_KEY });

const openAdd = () => {
  notice.value = "";
  problem.value = "";
  addProblem.value = "";
  name.value = "";
  password.value = "";
  attempted.value = false;
  addOpen.value = true;
};

const adding = useMutation({
  gcTime: 0,
  mutationFn: (request: { name: string; password: string }) => addPasskey(request.name, request.password),
  onSuccess: () => {
    addOpen.value = false;
    notice.value = TEXT.added;
  },
  onError: (error) => {
    password.value = "";
    attempted.value = false;
    passwordInput.value?.hide();
    addProblem.value = settingsErrorMessage(error, TEXT.addFailed);
  },
  onSettled: async () => {
    await refreshList();
  },
});

const submit = async () => {
  if (adding.isPending.value) return;
  addProblem.value = "";
  attempted.value = true;
  await nextTick();
  if (nameError.value) {
    focusElement(nameInput.value?.$el);
    return;
  }
  if (passwordError.value) {
    passwordInput.value?.focus();
    return;
  }
  adding.mutate({ name: name.value.trim(), password: password.value });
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
  if (!focusElement(addButton.value?.$el)) focusElement(heading.value);
});
</script>
