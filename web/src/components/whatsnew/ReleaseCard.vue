<template>
  <article>
    <Card class="gap-0 py-0">
      <CardHeader class="flex flex-wrap items-center gap-x-2.5 gap-y-1 px-4 py-4 sm:px-5">
        <h2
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
      </CardHeader>

      <CardContent v-if="groupsShown" class="border-t px-4 pt-3 pb-4 sm:px-5">
        <EntryGroups :entries="release.entries" />
      </CardContent>
      <p v-else-if="technical.length === 0" class="border-t px-4 py-3 text-muted-foreground sm:px-5">
        No changes are listed for this release.
      </p>

      <Collapsible v-if="technical.length > 0" v-model:open="technicalOpen">
        <Separator />
        <CardFooter class="px-4 py-1 sm:px-5">
          <CollapsibleTrigger as-child>
            <Button class="min-h-11 px-0" variant="link">
              {{ technicalToggleLabel(technical.length, technicalOpen) }}
            </Button>
          </CollapsibleTrigger>
        </CardFooter>
        <CollapsibleContent class="border-t px-4 pt-2 pb-3 sm:px-5">
          <EntryList aria-label="Technical changes" :entries="technical" />
        </CollapsibleContent>
      </Collapsible>
    </Card>
  </article>
</template>

<script lang="ts" setup>
import { computed, ref, useTemplateRef } from "vue";
import type { ChangelogRelease } from "@/types/Changelog";
import { focusElement } from "@/lib/focus";
import { displayVersion, normalizeVersion } from "@/utils/version";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter, CardHeader } from "@/components/ui/card";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { Separator } from "@/components/ui/separator";
import EntryGroups from "./EntryGroups.vue";
import EntryList from "./EntryList.vue";
import {
  formatReleaseDate,
  technicalEntries,
  technicalToggleLabel,
  visibleEntries,
} from "./changelogModel";

const props = defineProps<{ release: ChangelogRelease; installed: boolean }>();

const heading = useTemplateRef<HTMLElement>("heading");
const technicalOpen = ref(false);

const groupsShown = computed(() => visibleEntries(props.release.entries).length > 0);
const technical = computed(() => technicalEntries(props.release.entries));

defineExpose({ focusHeading: () => focusElement(heading.value) });
</script>
