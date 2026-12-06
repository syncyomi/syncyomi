<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-xl">
      <DialogHeader>
        <DialogTitle class="pr-8 break-words">Connect a device to "{{ apiKey.name }}"</DialogTitle>
        <DialogDescription>
          Scan this code in the app's sync settings to fill in the key, or type both values.
        </DialogDescription>
      </DialogHeader>
      <div class="flex flex-wrap items-start gap-4">
        <div
          aria-label="QR code with the API key"
          class="shrink-0 overflow-hidden rounded-lg bg-white"
          role="img"
        >
          <Qrcode
            background="#ffffff"
            foreground="#000000"
            level="Q"
            :margin="4"
            render-as="svg"
            :size="176"
            :value="apiKey.key"
          />
        </div>
        <div class="flex min-w-0 flex-[1_1_240px] flex-col gap-3">
          <div v-for="field in fields" :key="field.slug" class="flex flex-col gap-1">
            <span class="text-[13px] text-muted-foreground">
              {{ field.label }}
            </span>
            <div class="flex gap-2">
              <code
                class="min-w-0 flex-1 rounded-md border border-border bg-background px-3 py-2.5 font-mono text-[13px] break-all"
              >{{ field.value }}</code>
              <CopyButton class="shrink-0" :subject="field.subject" :value="field.value" />
            </div>
          </div>
        </div>
      </div>
    </DialogContent>
  </Dialog>
</template>

<script lang="ts" setup>
import { computed } from "vue";
import Qrcode from "qrcode.vue";
import { baseUrl } from "@/utils";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import CopyButton from "@/components/common/CopyButton.vue";

const props = defineProps<{ apiKey: APIKey }>();
const open = defineModel<boolean>("open", { required: true });

const serverAddress = computed(() =>
  new URL(baseUrl(), window.location.origin).href.replace(/\/$/, ""),
);

const fields = computed(() => [
  { slug: "address", label: "Server address", subject: "server address", value: serverAddress.value },
  { slug: "key", label: "API key", subject: "API key", value: props.apiKey.key },
]);
</script>
