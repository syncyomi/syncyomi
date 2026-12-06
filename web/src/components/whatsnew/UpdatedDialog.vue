<template>
  <Dialog :open="open" @update:open="onOpenChange">
    <DialogContent
      v-if="shown"
      class="max-h-[calc(100svh-2rem)] gap-0 overflow-y-auto p-0 sm:max-w-140"
      :show-close-button="false"
      @close-auto-focus="onCloseAutoFocus"
      @open-auto-focus="onOpenAutoFocus"
    >
      <DialogHeader class="gap-1.5 px-6 pt-6 pb-4 text-left sm:text-left">
        <Badge :class="GOOD_PILL" class="self-start" variant="secondary">Updated</Badge>
        <DialogTitle
          ref="title"
          class="text-xl leading-snug tracking-[-0.01em] break-words outline-none"
          tabindex="-1"
        >
          SyncYomi is now on {{ displayVersion(normalizeVersion(shown.release.version)) }}
        </DialogTitle>
        <DialogDescription class="text-sm">
          You were on {{ displayVersion(normalizeVersion(shown.previousVersion)) }}. Here is what changed.
        </DialogDescription>
      </DialogHeader>

      <div class="border-t border-border px-6 py-4">
        <EntryGroups :entries="shown.release.entries" layout="stacked" />
      </div>

      <p v-if="thanks" class="border-t border-border px-6 py-3.5 text-[13px] text-muted-foreground">
        <template v-for="(part, index) in thanks" :key="index"
          ><span v-if="part.kind === 'name'" class="font-medium text-foreground">{{ part.value }}</span
          ><template v-else>{{ part.value }}</template></template
        >
      </p>

      <div class="flex flex-wrap items-center gap-3 border-t border-border px-6 py-4">
        <RouterLink
          class="inline-flex min-h-11 grow items-center self-center rounded-sm font-medium text-link underline-offset-2 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          :to="{ name: 'WhatsNew' }"
          @click="seeAllReleases"
        >
          See all releases
        </RouterLink>
        <Button class="min-h-11 px-5" @click="onOpenChange(false)">Got it</Button>
      </div>
    </DialogContent>
  </Dialog>
</template>

<script lang="ts" setup>
import { computed, ref, shallowRef, useTemplateRef, watch } from "vue";
import { RouterLink, useRoute } from "vue-router";
import { useQuery } from "@tanstack/vue-query";
import { changelogQuery } from "@/api/changelogQueries";
import { focusElement } from "@/lib/focus";
import { displayVersion, normalizeVersion } from "@/utils/version";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import EntryGroups from "./EntryGroups.vue";
import { seenVersionDecision, thanksParts, visibleEntries, type SeenVersionDecision } from "./changelogModel";
import { readSeenVersion, rememberSeenVersion } from "./seenVersionStorage";
import { GOOD_PILL } from "./pills";

type Shown = Extract<SeenVersionDecision, { kind: "show" }>;

const OPEN_DIALOG_SELECTOR = "[role='dialog'], [role='alertdialog']";

const route = useRoute();
const changelog = useQuery(changelogQuery);
const title = useTemplateRef<InstanceType<typeof DialogTitle>>("title");
const open = ref(false);
const shown = shallowRef<Shown | null>(null);
let decided = false;
let leavingForReleases = false;
let focusBeforeOpen: Element | null = null;

const thanks = computed(() => (shown.value ? thanksParts(visibleEntries(shown.value.release.entries)) : null));

const anotherDialogIsOpen = (): boolean => document.querySelector(OPEN_DIALOG_SELECTOR) !== null;

const decide = () => {
  const history = changelog.data.value;
  if (decided || !history) return;
  const decision = seenVersionDecision(readSeenVersion(), history);
  if (decision.kind === "show" && anotherDialogIsOpen()) return;
  decided = true;
  if (decision.kind === "remember") rememberSeenVersion(history.current_version);
  if (decision.kind === "show") {
    focusBeforeOpen = document.activeElement;
    shown.value = decision;
    open.value = true;
  }
};

const onOpenChange = (next: boolean) => {
  if (next) return;
  const history = changelog.data.value;
  if (history) rememberSeenVersion(history.current_version);
  open.value = false;
};

const seeAllReleases = () => {
  leavingForReleases = true;
  onOpenChange(false);
};

const onOpenAutoFocus = (event: Event) => {
  event.preventDefault();
  focusElement(title.value?.$el);
};

const hadNoFocus = (): boolean =>
  focusBeforeOpen === null || focusBeforeOpen === document.body || !focusBeforeOpen.isConnected;

const onCloseAutoFocus = (event: Event) => {
  if (!leavingForReleases && !hadNoFocus()) return;
  leavingForReleases = false;
  event.preventDefault();
  focusElement(document.querySelector("#main-content h1"));
};

watch(() => changelog.data.value, decide, { immediate: true });
watch(() => route.fullPath, decide);
</script>
