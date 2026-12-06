<template>
  <span class="sr-only" role="status">{{ changelog.isLoading.value ? "Loading the release history" : "" }}</span>
  <div v-if="changelog.isLoading.value" aria-busy="true" class="flex flex-col gap-5">
    <Card v-for="placeholder in 2" :key="placeholder" class="gap-3 p-5">
      <Skeleton class="h-5 w-24" />
      <Skeleton class="h-4 w-80 max-w-full" />
      <Skeleton class="h-4 w-64 max-w-full" />
    </Card>
  </div>

  <LoadError
    v-else-if="changelog.isError.value || !changelog.data.value"
    message="Could not load the release history."
    @retry="changelog.refetch()"
  />

  <Empty v-else-if="releases.length === 0" class="border border-input">
    <EmptyDescription>No releases are listed yet.</EmptyDescription>
  </Empty>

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
      class="min-h-11 self-start px-0"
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
import { Card } from "@/components/ui/card";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";
import LoadError from "@/components/common/LoadError.vue";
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
