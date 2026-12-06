<template>
  <span class="sr-only" role="status">{{ changelog.isLoading.value ? "Loading the release history" : "" }}</span>
  <div v-if="changelog.isLoading.value" aria-busy="true" class="flex flex-col gap-5">
    <div
      v-for="placeholder in 2"
      :key="placeholder"
      class="flex flex-col gap-3 rounded-lg border border-border bg-card p-5"
    >
      <Skeleton class="h-5 w-24" />
      <Skeleton class="h-4 w-80 max-w-full" />
      <Skeleton class="h-4 w-64 max-w-full" />
    </div>
  </div>

  <div
    v-else-if="changelog.isError.value || !changelog.data.value"
    class="flex flex-wrap items-center gap-4 rounded-lg border border-border bg-card p-5"
    role="alert"
  >
    <p class="grow">Could not load the release history.</p>
    <Button class="min-h-11 px-4" variant="outline" @click="changelog.refetch()">Try again</Button>
  </div>

  <p
    v-else-if="releases.length === 0"
    class="rounded-lg border border-dashed border-input p-8 text-center text-muted-foreground"
  >
    No releases are listed yet.
  </p>

  <template v-else>
    <p v-if="developmentBuild" class="text-[13px] text-muted-foreground">
      This server is a development build, so no release is marked as installed.
    </p>
    <ul aria-label="Releases" class="flex flex-col gap-5">
      <li v-for="(release, index) in shownReleases" :key="release.version">
        <ReleaseCard
          :ref="(card) => rememberCard(index, card)"
          :installed="isInstalledRelease(release, currentVersion)"
          :release="release"
        />
      </li>
    </ul>
    <Button
      v-if="!showOlder && releases.length > RELEASES_SHOWN_FIRST"
      class="min-h-11 self-start px-0 text-link"
      variant="link"
      @click="revealOlder"
    >
      Show older releases
    </Button>
  </template>
</template>

<script lang="ts" setup>
import { computed, nextTick, ref, type ComponentPublicInstance } from "vue";
import { useQuery } from "@tanstack/vue-query";
import { changelogQuery } from "@/api/changelogQueries";
import { isDevelopmentVersion } from "@/utils/version";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import ReleaseCard from "./ReleaseCard.vue";
import { RELEASES_SHOWN_FIRST, isInstalledRelease } from "./changelogModel";

type CardHandle = InstanceType<typeof ReleaseCard>;

const changelog = useQuery(changelogQuery);
const showOlder = ref(false);
const cards = new Map<number, CardHandle>();

const releases = computed(() => changelog.data.value?.releases ?? []);
const currentVersion = computed(() => changelog.data.value?.current_version ?? "");
const developmentBuild = computed(() => isDevelopmentVersion(currentVersion.value));
const shownReleases = computed(() =>
  showOlder.value ? releases.value : releases.value.slice(0, RELEASES_SHOWN_FIRST),
);

const isCardHandle = (value: unknown): value is CardHandle =>
  typeof value === "object" && value !== null && "focusHeading" in value;

const rememberCard = (index: number, card: Element | ComponentPublicInstance | null) => {
  if (isCardHandle(card)) cards.set(index, card);
  else cards.delete(index);
};

const revealOlder = async () => {
  showOlder.value = true;
  await nextTick();
  cards.get(RELEASES_SHOWN_FIRST)?.focusHeading();
};
</script>
