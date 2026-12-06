<template>
  <section
    :aria-labelledby="headingId"
    class="flex flex-col rounded-lg border border-border bg-card text-card-foreground"
  >
    <div class="flex flex-wrap items-center gap-x-2.5 gap-y-1 px-4 py-4 sm:px-5">
      <h2
        :id="headingId"
        ref="heading"
        class="rounded-sm text-base font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
        tabindex="-1"
      >
        {{ displayVersion(normalizeVersion(release.version)) }}
      </h2>
      <Badge v-if="installed" variant="secondary">Installed</Badge>
      <span class="grow" />
      <time class="text-[13px] text-muted-foreground" :datetime="release.date">
        {{ formatReleaseDate(release.date) }}
      </time>
    </div>

    <div v-if="groupsShown" class="border-t border-border px-4 pt-3 pb-4 sm:px-5">
      <EntryGroups :entries="release.entries" />
    </div>
    <p
      v-else-if="technical.length === 0"
      class="border-t border-border px-4 py-3 text-muted-foreground sm:px-5"
    >
      No changes are listed for this release.
    </p>

    <template v-if="technical.length > 0">
      <div class="border-t border-border px-4 py-1 sm:px-5">
        <Button
          :aria-controls="technicalId"
          :aria-expanded="technicalOpen"
          class="min-h-11 px-0 text-link"
          variant="link"
          @click="technicalOpen = !technicalOpen"
        >
          {{ technicalToggleLabel(technical.length, technicalOpen) }}
        </Button>
      </div>
      <div :id="technicalId" class="border-t border-border px-4 pt-2 pb-3 sm:px-5" :hidden="!technicalOpen">
        <EntryList v-if="technicalOpen" aria-label="Technical changes" :entries="technical" />
      </div>
    </template>
  </section>
</template>

<script lang="ts" setup>
import { computed, ref, useId, useTemplateRef } from "vue";
import type { ChangelogRelease } from "@/types/Changelog";
import { focusElement } from "@/lib/focus";
import { displayVersion, normalizeVersion } from "@/utils/version";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import EntryGroups from "./EntryGroups.vue";
import EntryList from "./EntryList.vue";
import {
  formatReleaseDate,
  technicalEntries,
  technicalToggleLabel,
  visibleEntries,
} from "./changelogModel";

const props = defineProps<{ release: ChangelogRelease; installed: boolean }>();

const headingId = useId();
const technicalId = useId();
const heading = useTemplateRef<HTMLElement>("heading");
const technicalOpen = ref(false);

const groupsShown = computed(() => visibleEntries(props.release.entries).length > 0);
const technical = computed(() => technicalEntries(props.release.entries));

defineExpose({ focusHeading: () => focusElement(heading.value) });
</script>
