<template>
  <Dialog :open="open" @update:open="onOpenChange">
    <DialogContent
      :aria-describedby="undefined"
      class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-md"
      @close-auto-focus="emit('closeAutoFocus', $event)"
      @open-auto-focus="selectName"
    >
      <form class="grid gap-4" novalidate @submit.prevent="submit">
        <DialogHeader>
          <DialogTitle class="pr-8">Rename device</DialogTitle>
        </DialogHeader>
        <Field :data-invalid="nameError ? 'true' : undefined">
          <FieldLabel :for="inputId">Name</FieldLabel>
          <Input
            :id="inputId"
            ref="nameInput"
            v-model="name"
            :aria-describedby="describedBy"
            :aria-invalid="nameError ? 'true' : undefined"
            autocomplete="off"
            class="h-11"
          />
          <FieldDescription v-if="reportedName" :id="descriptionId">
            Reported as "{{ reportedName }}".
          </FieldDescription>
          <FieldError v-if="nameError" :id="errorId">{{ nameError }}</FieldError>
        </Field>
        <Alert v-if="failure" variant="destructive">
          <AlertDescription>{{ failure }}</AlertDescription>
        </Alert>
        <DialogFooter>
          <Button
            v-if="device?.display_name"
            :aria-disabled="rename.isPending.value ? 'true' : undefined"
            class="min-h-11 aria-disabled:opacity-60 sm:mr-auto"
            type="button"
            variant="ghost"
            @click="save('')"
          >
            Reset name
          </Button>
          <DialogClose as-child>
            <Button
              :aria-disabled="rename.isPending.value ? 'true' : undefined"
              class="min-h-11 aria-disabled:opacity-60"
              type="button"
              variant="outline"
            >
              Cancel
            </Button>
          </DialogClose>
          <Button
            :aria-disabled="rename.isPending.value ? 'true' : undefined"
            class="min-h-11 aria-disabled:opacity-60"
            type="submit"
          >
            Save
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>

<script lang="ts" setup>
import { computed, nextTick, ref, useId, useTemplateRef, watch } from "vue";
import { useMutation, useQueryClient } from "@tanstack/vue-query";
import { toast } from "vue-sonner";
import { APIClient } from "@/api/APIClient";
import { ApiError } from "@/api/ApiError";
import { syncKeys } from "@/api/syncQueries";
import { focusElement } from "@/lib/focus";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Field, FieldDescription, FieldError, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { renameError, renameStep } from "./renameDevice";
import { deviceName } from "./syncKeyModel";

const NOT_FOUND = 404;

const props = defineProps<{ keyValue: string; device: SyncDevice | null }>();
const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ closeAutoFocus: [event: Event] }>();

const inputId = useId();
const descriptionId = useId();
const errorId = useId();
const queryClient = useQueryClient();
const nameInput = useTemplateRef<InstanceType<typeof Input>>("nameInput");

const name = ref("");
const nameError = ref("");
const failure = ref("");

const reportedName = computed(() => {
  const device = props.device;
  if (!device?.device_name) return "";
  return device.display_name || device.device_name !== deviceName(device) ? device.device_name : "";
});

const describedBy = computed(() => {
  const ids = [reportedName.value ? descriptionId : "", nameError.value ? errorId : ""].filter(Boolean);
  return ids.length ? ids.join(" ") : undefined;
});

watch(
  open,
  (isOpen) => {
    if (!isOpen) return;
    name.value = props.device ? deviceName(props.device) : "";
    nameError.value = "";
    failure.value = "";
  },
  { immediate: true },
);

const selectName = (event: Event) => {
  const input: unknown = nameInput.value?.$el;
  if (!(input instanceof HTMLInputElement)) return;
  event.preventDefault();
  input.focus();
  input.select();
};

const rename = useMutation({
  mutationFn: ({ device, newName }: { device: SyncDevice; newName: string }) =>
    APIClient.sync.renameDevice(props.keyValue, device.id, newName),
  onSuccess: (renamed, { newName }) => {
    queryClient.setQueryData<SyncDevice[]>(syncKeys.devices(props.keyValue), (list) =>
      list?.map((device) => (device.id === renamed.id ? renamed : device)),
    );
    void queryClient.invalidateQueries({ queryKey: syncKeys.devices(props.keyValue) });
    void queryClient.invalidateQueries({ queryKey: syncKeys.log(props.keyValue) });
    open.value = false;
    toast.success(newName ? "Device renamed" : "Name reset");
  },
  onError: (error) => {
    if (error instanceof ApiError && error.status === NOT_FOUND) {
      void queryClient.invalidateQueries({ queryKey: syncKeys.devices(props.keyValue) });
      open.value = false;
      toast.error("Device no longer exists");
      return;
    }
    failure.value = renameError(error);
  },
});

const save = (newName: string) => {
  if (!props.device || rename.isPending.value) return;
  failure.value = "";
  rename.mutate({ device: props.device, newName });
};

const submit = async () => {
  if (!props.device || rename.isPending.value) return;
  const step = renameStep(props.device, name.value);
  switch (step.kind) {
    case "unchanged":
      open.value = false;
      return;
    case "invalid":
      nameError.value = step.message;
      await nextTick();
      focusElement(nameInput.value?.$el);
      return;
    case "save":
      nameError.value = "";
      save(step.name);
  }
};

const onOpenChange = (next: boolean) => {
  if (!next && rename.isPending.value) return;
  open.value = next;
};
</script>
