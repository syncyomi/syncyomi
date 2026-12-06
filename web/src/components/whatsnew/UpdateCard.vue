<template>
  <section :aria-labelledby="headingId">
    <Card class="gap-0 border-blue-200 bg-blue-50 py-0 dark:border-blue-900 dark:bg-[#0B1220]">
      <CardHeader class="flex flex-wrap items-center gap-x-5 gap-y-3 p-4 sm:p-5">
        <div class="flex min-w-0 flex-[1_1_280px] flex-col gap-0.5">
          <div class="flex flex-wrap items-center gap-2.5">
            <h2 :id="headingId" class="text-lg font-semibold">{{ newVersion }} is available</h2>
            <Badge variant="info">Newer version</Badge>
          </div>
          <CardDescription>{{ releasedLine }}</CardDescription>
        </div>
        <CardAction v-if="pageUrl" class="self-center">
          <Button as-child class="min-h-11 px-3.5" variant="outline">
            <ExternalLink :href="pageUrl">View release notes</ExternalLink>
          </Button>
        </CardAction>
      </CardHeader>

      <CardContent class="flex flex-col gap-2 border-t border-blue-200 px-4 py-4 sm:px-5 dark:border-blue-900">
        <h3 class="text-[15px] font-semibold">How to update</h3>
        <p class="text-[13px] text-muted-foreground">
          With Docker, run this where your compose file is. Your data stays in place.
        </p>
        <CopyField class="bg-background" subject="update command" :value="UPDATE_COMMAND" />
        <p class="text-[13px] text-muted-foreground">
          This works when your compose file uses the latest tag. If it pins a version, change that first.
        </p>
        <p class="text-[13px] text-muted-foreground">
          Not on Docker?
          <ExternalLink v-if="pageUrl" :class="INLINE_LINK" :href="pageUrl">{{ downloadLabel }}</ExternalLink
          ><template v-else>{{ downloadLabel }}</template>
          and replace the old file.
        </p>
      </CardContent>
    </Card>
  </section>
</template>

<script lang="ts" setup>
import { computed, useId } from "vue";
import type { GithubRelease } from "@/types/Update";
import { displayVersion, normalizeVersion, releasePageUrl } from "@/utils/version";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader } from "@/components/ui/card";
import CopyField from "@/components/common/CopyField.vue";
import ExternalLink from "@/components/common/ExternalLink.vue";
import { INLINE_LINK } from "@/components/common/linkStyles";
import { formatPublishedDate } from "./changelogModel";

const UPDATE_COMMAND = "docker compose pull && docker compose up -d";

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
