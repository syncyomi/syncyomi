<template>
  <v-card :loading="isLoading" variant="flat">
    <v-card-title class="d-flex align-center">
      API Keys
      <v-spacer></v-spacer>
      <AddApiKey />
    </v-card-title>
    <v-card-subtitle class="mb-3"> Manage API Keys.</v-card-subtitle>

    <template #loader>
      <v-progress-linear
        :active="isLoading"
        color="primary"
        height="4"
        indeterminate
      ></v-progress-linear>
    </template>
    <v-divider></v-divider>

    <div v-if="!isLoading">
      <v-card-item v-if="dataTableComputed.length <= 0">
        <h3 class="text-center">No Api keys!</h3>
      </v-card-item>

      <v-table v-if="data && dataTableComputed.length > 0">
        <thead>
          <tr>
            <th class="text-left">Name</th>
            <th class="text-left">Key</th>
            <th class="text-left">Sync</th>
          </tr>
        </thead>
        <tbody v-if="data && dataTableComputed.length > 0">
          <template v-for="(item, index) in dataTableComputed" :key="index">
            <tr>
              <td>{{ item.name }}</td>
              <td>
                <v-text-field
                  variant="underlined"
                  :model-value="item.key"
                  :readonly="true"
                  :type="showPassword[index] ? 'text' : 'password'"
                >
                  <template #append-inner>
                    <v-icon class="mr-2" @click="togglePasswordVisibility(index)">
                      mdi-eye{{ showPassword[index] ? "-off" : "" }}
                    </v-icon>
                    <v-icon class="mr-2" @click="showQrCode(item.key)">
                      mdi-qrcode
                    </v-icon>
                    <v-icon @click="copyToClipboard(item.key)">
                      mdi-content-copy
                    </v-icon>
                  </template>
                  <template #append>
                    <v-icon @click="showDeleteConfirmation(item.key)"
                      >mdi-file-document-remove
                    </v-icon>
                  </template>
                </v-text-field>
              </td>
              <td>
                <v-btn
                  size="small"
                  variant="text"
                  :append-icon="expandedKey === item.key ? 'mdi-chevron-up' : 'mdi-chevron-down'"
                  @click="toggleDetails(item.key)"
                >
                  Details
                </v-btn>
              </td>
            </tr>
            <tr v-if="expandedKey === item.key">
              <td colspan="3" class="pa-0">
                <sync-key-details
                  :api-key="item.key"
                  @restored="onRestored"
                  @error="onDetailsError"
                />
              </td>
            </tr>
          </template>
        </tbody>
      </v-table>
    </div>

    <v-snackbar
      v-model="snackbarVisible"
      :color="snackbarColor"
      :timeout="snackbarTimeout"
      variant="elevated"
    >
      {{ snackbarMessage }}
    </v-snackbar>

    <qr-code-modal ref="qrCodeModal" />

    <confirmation-modal
      ref="deleteConfirmationModal"
      confirm-label="Delete"
      title="Delete Api Key"
      message="Are you sure you want to delete this Api key?"
      @confirmed="confirmedDeleteNotification"
      @canceled="canceledDeleteNotification"
    />
  </v-card>
</template>

<script lang="ts" setup>
import { APIClient } from "@/api/APIClient";
import { computed, reactive, Ref, ref, watch } from "vue";
import { useMutation, useQuery, useQueryClient } from "@tanstack/vue-query";
import ConfirmationModal from "@/components/modals/DeleteConfirmationModal.vue";
import QrCodeModal from "@/components/modals/ShowQRCode.vue";
import AddApiKey from "@/components/modals/AddApiKey.vue";
import SyncKeyDetails from "@/components/settings/SyncKeyDetails.vue";

interface ShowPassword {
  [index: number]: boolean;
}

const expandedKey: Ref<string | null> = ref(null);

const toggleDetails = (key: string) => {
  expandedKey.value = expandedKey.value === key ? null : key;
};

const onRestored = () => {
  snackbarVisible.value = true;
  snackbarMessage.value = "Sync data restored!";
  snackbarColor.value = "success";
};

const onDetailsError = (message: string) => {
  console.error("Sync details error:", message);
  snackbarVisible.value = true;
  snackbarMessage.value = message || "Error restoring sync data!";
  snackbarColor.value = "error";
};

const snackbarVisible: Ref<boolean> = ref(false);
const snackbarMessage: Ref<string> = ref("Config updated successfully!");
const snackbarColor: Ref<string> = ref("success");
// an error explains what to do (a restore refused because the data moved), so it stays longer
const snackbarTimeout = computed(() =>
  snackbarColor.value === "error" ? 8000 : 1500,
);
const qrCodeModal = ref<InstanceType<typeof QrCodeModal> | null>(null);
const deleteConfirmationModal = ref<InstanceType<typeof ConfirmationModal> | null>(
  null
);
const selectedApiKey: Ref<string> = ref("");
const showPassword: ShowPassword = reactive({});

// Get QueryClient from context
const queryClient = useQueryClient();

const { isLoading, isError, data } = useQuery({
  queryKey: ["apiKeys"],
  queryFn: () => APIClient.apikeys.getAll(),
  retry: false,
  refetchOnWindowFocus: false,
});

watch(
  () => isError,
  (newVal) => {
    if (newVal && isError.value) {
      console.error("Error fetching API Keys:", isError.value);
      snackbarMessage.value = "Error fetching API Keys!";
      snackbarColor.value = "error";
      snackbarVisible.value = true;
    }
  },
);

const deleteApiKey = useMutation({
  mutationFn: (name: string) => APIClient.apikeys.delete(name),
  onSuccess: () => {
    snackbarVisible.value = true;
    snackbarMessage.value = "Api Key deleted successfully!";
    snackbarColor.value = "success";
    queryClient.invalidateQueries({ queryKey: ["apiKeys"] });
  },
  onError: (error) => {
    console.log(error);
    snackbarVisible.value = true;
    snackbarMessage.value = "Error deleting Api Key!";
    snackbarColor.value = "error";
  },
});

const togglePasswordVisibility = (index: number) => {
  showPassword[index] = !showPassword[index];
};

const showDeleteConfirmation = (key: string) => {
  selectedApiKey.value = key;
  deleteConfirmationModal.value?.showModal();
};

const confirmedDeleteNotification = () => {
  deleteApiKey.mutate(selectedApiKey.value);
};

const canceledDeleteNotification = () => {
  selectedApiKey.value = "";
};

const showQrCode = (key: string) => {
  qrCodeModal.value?.showModal(key);
}

const dataTableComputed = computed(() => {
  if (data.value && data.value.length > 0) {
    return data.value.map((item: APIKey) => ({
      name: item.name,
      key: item.key,
    }));
  } else {
    return [];
  }
});

const copyToClipboard = async (text: string) => {
  try {
    await navigator.clipboard.writeText(text);
    snackbarVisible.value = true;
    snackbarMessage.value = "Copied to clipboard!";
  } catch (err) {
    snackbarVisible.value = true;
    snackbarMessage.value = "Error copying to clipboard!";
    snackbarColor.value = "error";
    console.error("Copy to clipboard failed:", err);
  }
};
</script>

<style scoped></style>
