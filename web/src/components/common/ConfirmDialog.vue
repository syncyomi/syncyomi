<template>
  <AlertDialog :open="open" @update:open="onOpenChange">
    <AlertDialogContent @close-auto-focus="emit('closeAutoFocus', $event)">
      <AlertDialogHeader>
        <AlertDialogTitle class="break-words">{{ title }}</AlertDialogTitle>
        <AlertDialogDescription>{{ description }}</AlertDialogDescription>
      </AlertDialogHeader>
      <AlertDialogFooter>
        <AlertDialogCancel as-child>
          <Button
            :aria-disabled="pending ? 'true' : undefined"
            class="min-h-11 aria-disabled:opacity-60"
            variant="outline"
          >
            Cancel
          </Button>
        </AlertDialogCancel>
        <Button
          :aria-disabled="pending ? 'true' : undefined"
          class="min-h-11 aria-disabled:opacity-60"
          variant="destructive"
          @click="confirm"
        >
          {{ pending ? pendingLabel : confirmLabel }}
        </Button>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>
</template>

<script lang="ts" setup>
import { Button } from "@/components/ui/button";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";

const props = defineProps<{
  title: string;
  description: string;
  confirmLabel: string;
  pendingLabel: string;
  pending: boolean;
}>();
const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ confirm: []; closeAutoFocus: [event: Event] }>();

const confirm = () => {
  if (!props.pending) emit("confirm");
};

const onOpenChange = (next: boolean) => {
  if (!next && props.pending) return;
  open.value = next;
};
</script>
