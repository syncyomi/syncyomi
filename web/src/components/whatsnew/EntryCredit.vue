<template>
  <span class="inline-flex flex-wrap items-center gap-x-2 text-[13px] text-muted-foreground">
    <template v-if="entry.author">
      <span
        aria-hidden="true"
        class="inline-flex size-5.5 shrink-0 items-center justify-center rounded-full bg-secondary text-[11px] font-semibold text-foreground"
      >
        {{ initialOf(entry.author) }}
      </span>
      <ExternalLink :class="LINK_CLASS" class="text-link" :href="contributorUrl(entry.author)"
        >@{{ entry.author }}</ExternalLink
      >
      <Badge v-if="entry.first_contribution" :class="PILL_TONES.good" variant="secondary">
        First contribution
      </Badge>
    </template>
    <ExternalLink
      v-if="hasPullRequest(entry.pr)"
      :class="LINK_CLASS"
      class="font-mono text-muted-foreground hover:text-foreground"
      :href="pullRequestUrl(entry.pr)"
      ><span class="sr-only">Pull request </span>#{{ entry.pr }}</ExternalLink
    >
  </span>
</template>

<script lang="ts" setup>
import type { ChangelogEntry } from "@/types/Changelog";
import { Badge } from "@/components/ui/badge";
import ExternalLink from "@/components/common/ExternalLink.vue";
import { PILL_TONES } from "@/components/common/pillTones";
import { contributorUrl, hasPullRequest, initialOf, pullRequestUrl } from "./changelogModel";

const LINK_CLASS =
  "inline-flex min-h-11 items-center rounded-sm underline-offset-2 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring sm:min-h-10";

defineProps<{ entry: ChangelogEntry }>();
</script>
