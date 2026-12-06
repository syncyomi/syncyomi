<template>
  <section
    :aria-labelledby="headingId"
    class="flex flex-col rounded-lg border border-blue-200 bg-blue-50 text-card-foreground dark:border-blue-900 dark:bg-[#0B1220]"
  >
    <div class="flex flex-wrap items-center gap-x-5 gap-y-3 p-4 sm:p-5">
      <div class="flex min-w-0 flex-[1_1_280px] flex-col gap-0.5">
        <div class="flex flex-wrap items-center gap-2.5">
          <h2 :id="headingId" class="text-lg font-semibold">{{ newVersion }} is available</h2>
          <Badge :class="PILL_TONES.active" variant="secondary">Newer version</Badge>
        </div>
        <p class="text-muted-foreground">{{ releasedLine }}</p>
      </div>
      <ExternalLink
        v-if="pageUrl"
        :class="cn(buttonVariants({ variant: 'outline' }), 'min-h-11 px-3.5')"
        data-slot="button"
        :href="pageUrl"
        >View release notes</ExternalLink
      >
    </div>

    <div class="flex flex-col gap-2 border-t border-blue-200 px-4 py-4 sm:px-5 dark:border-blue-900">
      <h3 class="text-[15px] font-semibold">How to update</h3>
      <p class="text-[13px] text-muted-foreground">
        With Docker, run this where your compose file is. Your data stays in place.
      </p>
      <div class="flex flex-wrap items-center gap-2">
        <code
          class="min-w-0 flex-[1_1_320px] rounded-md border border-border bg-background px-3 py-2.5 font-mono text-[13px] break-words"
          >{{ UPDATE_COMMAND }}</code
        >
        <CopyButton subject="update command" :value="UPDATE_COMMAND" />
      </div>
      <p class="text-[13px] text-muted-foreground">
        This works when your compose file uses the latest tag. If it pins a version, change that first.
      </p>
      <p class="text-[13px] text-muted-foreground">
        Not on Docker?
        <ExternalLink v-if="pageUrl" :class="INLINE_LINK" :href="pageUrl">{{ downloadLabel }}</ExternalLink
        ><template v-else>{{ downloadLabel }}</template>
        and replace the old file.
      </p>
    </div>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import type { GithubRelease } from "@/types/Update";
import { cn } from "@/lib/utils";
import { displayVersion, normalizeVersion, releasePageUrl } from "@/utils/version";
import { Badge } from "@/components/ui/badge";
import { buttonVariants } from "@/components/ui/button";
import CopyButton from "@/components/common/CopyButton.vue";
import ExternalLink from "@/components/common/ExternalLink.vue";
import { PILL_TONES } from "@/components/common/pillTones";
import { formatPublishedDate } from "./changelogModel";

const UPDATE_COMMAND = "docker compose pull && docker compose up -d";
const INLINE_LINK =
  "rounded-sm font-medium text-link underline-offset-2 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring";

const props = defineProps<{ release: GithubRelease; currentVersion: string }>();

const headingId = useId();

const newVersion = computed(() => displayVersion(normalizeVersion(props.release.tag_name)));
const pageUrl = computed(() =>
  typeof props.release.html_url === "string" ? releasePageUrl(props.release.html_url) : null,
);
const downloadLabel = computed(() => `Get ${newVersion.value} from the release page`);

const releasedLine = computed(() => {
  const released = formatPublishedDate(props.release.published_at);
  const current = props.currentVersion ? displayVersion(normalizeVersion(props.currentVersion)) : "";
  if (released && current) return `Released ${released} · you have ${current}`;
  if (released) return `Released ${released}`;
  return current ? `You have ${current}` : "";
});
</script>
