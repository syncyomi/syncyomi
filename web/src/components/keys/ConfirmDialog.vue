<template>
  <AlertDialog :open="open" @update:open="onOpenChange">
    <AlertDialogContent @close-auto-focus="emit('closeAutoFocus', $event)">
      <AlertDialogHeader>
        <AlertDialogTitle class="break-words">{{ title }}</AlertDialogTitle>
        <AlertDialogDescription>{{ description }}</AlertDialogDescription>
      </AlertDialogHeader>
      <AlertDialogFooter>
        <AlertDialogCancel as-child>
          <Button class="min-h-11" :disabled="pending" variant="outline">Cancel</Button>
        </AlertDialogCancel>
        <Button class="min-h-11" :disabled="pending" variant="destructive" @click="emit('confirm')">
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

const onOpenChange = (next: boolean) => {
  if (!next && props.pending) return;
  open.value = next;
};
</script>
