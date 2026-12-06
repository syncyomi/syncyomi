<template>
  <span class="inline-flex flex-wrap items-center gap-x-2 text-[0.8125rem] text-muted-foreground">
    <template v-if="entry.author">
      <Avatar aria-hidden="true" class="size-5.5">
        <AvatarImage
          v-if="avatarUrl(entry.author)"
          alt=""
          referrer-policy="no-referrer"
          :src="avatarUrl(entry.author) ?? ''"
        />
        <AvatarFallback class="text-[0.6875rem] font-semibold text-foreground">
          {{ initialOf(entry.author) }}
        </AvatarFallback>
      </Avatar>
      <Button as-child :class="LINK_CLASS" variant="link">
        <ExternalLink :href="contributorUrl(entry.author)">@{{ entry.author }}</ExternalLink>
      </Button>
      <Badge v-if="entry.first_contribution" variant="good">First contribution</Badge>
    </template>
    <Button
      v-if="hasPullRequest(entry.pr)"
      as-child
      :class="LINK_CLASS"
      class="font-mono text-muted-foreground! hover:text-foreground!"
      variant="link"
    >
      <ExternalLink :href="pullRequestUrl(entry.pr)"
        ><span class="sr-only">Pull request </span>#{{ entry.pr }}</ExternalLink
      >
    </Button>
  </span>
</template>

<script lang="ts" setup>
import type { ChangelogEntry } from "@/types/Changelog";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import ExternalLink from "@/components/common/ExternalLink.vue";
import { avatarUrl, contributorUrl, hasPullRequest, initialOf, pullRequestUrl } from "./changelogModel";

const LINK_CLASS = "h-auto min-h-11 px-0 text-[0.8125rem] font-normal sm:min-h-10";

defineProps<{ entry: ChangelogEntry }>();
</script>
