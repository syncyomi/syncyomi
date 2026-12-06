<template>
  <div class="mx-auto flex w-full max-w-240 flex-col gap-5">
    <PageHeader description="Every change to SyncYomi, and who made it." title="What's new" />
    <UpdateCard v-if="release" :current-version="config?.version ?? ''" :release="release" />
    <ReleaseHistory />
  </div>
</template>

<script lang="ts" setup>
import { useQuery } from "@tanstack/vue-query";
import { configQuery } from "@/api/configQueries";
import { useAvailableRelease } from "@/api/updateQueries";
import PageHeader from "@/components/shell/PageHeader.vue";
import ReleaseHistory from "@/components/whatsnew/ReleaseHistory.vue";
import UpdateCard from "@/components/whatsnew/UpdateCard.vue";

const { data: config } = useQuery(configQuery);
const release = useAvailableRelease();
</script>
