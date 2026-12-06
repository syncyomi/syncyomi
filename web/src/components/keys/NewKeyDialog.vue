<template>
  <Dialog v-model:open="open">
    <DialogTrigger as-child>
      <Button class="min-h-11 px-4">{{ triggerLabel }}</Button>
    </DialogTrigger>
    <DialogContent class="sm:max-w-md">
      <form class="grid gap-4" novalidate @submit.prevent="submit">
        <DialogHeader>
          <DialogTitle>New API key</DialogTitle>
          <DialogDescription>
            Devices that use the same key share one library. Name it after the person or library it
            is for.
          </DialogDescription>
        </DialogHeader>
        <div class="grid gap-2">
          <Label :for="inputId">Name</Label>
          <Input
            :id="inputId"
            ref="nameInput"
            v-model="name"
            :aria-describedby="nameError ? errorId : undefined"
            :aria-invalid="nameError ? 'true' : undefined"
            autocomplete="off"
            class="h-11"
          />
          <p v-if="nameError" :id="errorId" class="text-sm text-destructive">{{ nameError }}</p>
        </div>
        <p v-if="createFailed" class="text-sm text-destructive" role="alert">
          Could not create the key. Try again.
        </p>
        <DialogFooter>
          <DialogClose as-child>
            <Button class="min-h-11" type="button" variant="outline">Cancel</Button>
          </DialogClose>
          <Button class="min-h-11" :disabled="create.isPending.value" type="submit">
            Create key
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>

<script lang="ts" setup>
import { nextTick, ref, useId, useTemplateRef, watch } from "vue";
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { APIClient } from "@/api/APIClient";
import { syncKeys } from "@/api/syncQueries";
import { focusElement } from "@/lib/focus";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";

withDefaults(defineProps<{ triggerLabel?: string }>(), { triggerLabel: "New API key" });

const inputId = useId();
const errorId = useId();
const queryClient = useQueryClient();
const nameInput = useTemplateRef<InstanceType<typeof Input>>("nameInput");

const open = ref(false);
const name = ref("");
const nameError = ref("");
const createFailed = ref(false);

watch(open, (isOpen) => {
  if (isOpen) return;
  name.value = "";
  nameError.value = "";
  createFailed.value = false;
});

const create = useMutation({
  mutationFn: (keyName: string) => APIClient.apikeys.create({ name: keyName, scopes: [] }),
  onSuccess: (_result, keyName) => {
    void queryClient.invalidateQueries({ queryKey: syncKeys.apiKeys() });
    open.value = false;
    toast.success(`API key "${keyName}" created`);
  },
  onError: () => {
    createFailed.value = true;
  },
});

const submit = async () => {
  const trimmed = name.value.trim();
  createFailed.value = false;
  if (!trimmed) {
    nameError.value = "Enter a name for the key.";
    await nextTick();
    focusElement(nameInput.value?.$el);
    return;
  }
  nameError.value = "";
  create.mutate(trimmed);
};
</script>
