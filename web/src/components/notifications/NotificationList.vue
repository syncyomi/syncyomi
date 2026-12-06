<template>
  <div v-if="listQuery.isLoading.value" aria-busy="true" class="flex flex-col gap-5">
    <span class="sr-only">Loading notifications</span>
    <Card v-for="placeholder in 2" :key="placeholder" class="gap-3 py-5">
      <CardHeader class="gap-3 px-5">
        <Skeleton class="h-5 w-40" />
        <Skeleton class="h-4 w-64 max-w-full" />
      </CardHeader>
    </Card>
  </div>

  <Alert v-else-if="listQuery.isError.value">
    <AlertTitle class="line-clamp-none">Could not load your notifications.</AlertTitle>
    <AlertDescription class="mt-2">
      <Button class="min-h-11 px-4" variant="outline" @click="listQuery.refetch()">Try again</Button>
    </AlertDescription>
  </Alert>

  <template v-else>
    <ul v-if="list.length" aria-label="Notifications" class="flex flex-col gap-5">
      <li v-for="notification in list" :key="notification.id">
        <NotificationCard
          :ref="(card) => rememberCard(notification.id, card)"
          :notification="notification"
          @edit="openEdit(notification)"
        />
      </li>
    </ul>

    <section :aria-labelledby="addHeadingId">
      <Card class="gap-3 border-dashed border-input bg-transparent py-4 shadow-none sm:py-5">
        <CardHeader class="gap-0.5 px-4 sm:px-5">
          <h2 :id="addHeadingId" class="text-[15px] font-semibold">
            {{ list.length ? "Add another" : "Where should messages go?" }}
          </h2>
          <CardDescription v-if="list.length" class="text-[13px]">
            Pick where the messages should go.
          </CardDescription>
          <CardDescription v-else>
            Notifications send a message to Discord, Telegram, ntfy, Notifiarr or your own webhook
            when something happens on the server: a sync starts, finishes or fails, a login is
            blocked, or an update is out. Pick where the messages should go to set one up.
          </CardDescription>
        </CardHeader>
        <CardContent class="px-4 sm:px-5">
          <TypePicker @pick="openCreate" />
        </CardContent>
      </Card>
    </section>
  </template>

  <NotificationDialog
    v-model:open="dialogOpen"
    :notification="editing"
    :type="pickedType"
    @deleted="focusAfterRemoving"
  />
</template>

<script lang="ts" setup>
import { computed, nextTick, ref, useId, watch, type ComponentPublicInstance } from "vue";
import { useQuery } from "@tanstack/vue-query";
import { notificationsQuery } from "@/api/notificationQueries";
import type { Notification, NotificationType } from "@/types/Notification";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import NotificationCard from "./NotificationCard.vue";
import NotificationDialog from "./NotificationDialog.vue";
import TypePicker from "./TypePicker.vue";

type CardHandle = InstanceType<typeof NotificationCard>;

const emit = defineEmits<{ emptied: [] }>();

const addHeadingId = useId();
const cards = new Map<number, CardHandle>();
let removedAt: number | null = null;

const isCardHandle = (value: unknown): value is CardHandle =>
  typeof value === "object" && value !== null && "focusHeading" in value;

const rememberCard = (id: number, card: Element | ComponentPublicInstance | null) => {
  if (isCardHandle(card)) cards.set(id, card);
  else cards.delete(id);
};

const listQuery = useQuery(notificationsQuery);

const list = computed(() => listQuery.data.value ?? []);
const dialogOpen = ref(false);
const editing = ref<Notification | undefined>();
const pickedType = ref<NotificationType | undefined>();

const openCreate = (type?: NotificationType) => {
  editing.value = undefined;
  pickedType.value = type;
  dialogOpen.value = true;
};

const openEdit = (notification: Notification) => {
  editing.value = notification;
  pickedType.value = undefined;
  dialogOpen.value = true;
};

const focusAfterRemoving = () => {
  const id = editing.value?.id;
  removedAt = list.value.findIndex((notification) => notification.id === id);
};

watch(listQuery.isError, (failed) => {
  if (failed) removedAt = null;
});

watch(list, async (current) => {
  if (removedAt === null || removedAt < 0) return;
  const index = removedAt;
  removedAt = null;
  await nextTick();
  if (current.length === 0) {
    emit("emptied");
    return;
  }
  const next = current[Math.min(index, current.length - 1)];
  if (next) cards.get(next.id)?.focusHeading();
});

defineExpose({ startAdding: () => openCreate() });
</script>
