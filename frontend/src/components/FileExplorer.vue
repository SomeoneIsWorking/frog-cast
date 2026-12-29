<script setup lang="ts">
import { computed, ref } from "vue";
import { useToast } from "vue-toastification";
import { useCastStore } from "../stores/cast";
import { useLibraryStore } from "../stores/library";
import { ArrowRightCircle } from "lucide-vue-next";
import FileSelector from "./FileSelector.vue";
import History from "./History.vue";
import LoadingIcon from "./LoadingIcon.vue";
import { isAcceptedFileWithHttp, isWebUrl } from "@/utils/file";
const emit = defineEmits<{
  options: [];
}>();

const store = useCastStore();
const libraryStore = useLibraryStore();
const toast = useToast();
const selectedFile = ref("");
const isLoading = ref(false);

const isRemote = computed(() => libraryStore.browseSource.kind === "remote");

// open readies a file, page or history entry of the chosen instance.
const open = async (path: string) => {
  if (isLoading.value) return;
  if (!isRemote.value && !store.selectedDevice) {
    toast.warning("Select a device in the Devices tab first.");
    return;
  }
  isLoading.value = true;
  try {
    await store.prepare(path, libraryStore.browseSource);
    emit("options");
  } finally {
    isLoading.value = false;
  }
};

const acceptedExtensions = [
  "mp4",
  "mkv",
  "avi",
  "mov",
  "wmv",
  "flv",
  "webm",
  "m3u8",
];
</script>

<template>
  <div class="file-explorer h-full flex flex-col">
    <div class="pm-2">
      <FileSelector
        v-model="selectedFile"
        :accepted-extensions="acceptedExtensions"
        :url-only="isRemote"
      >
        <button
          @click="open(selectedFile)"
          :disabled="
            !selectedFile ||
            isLoading ||
            (isRemote && !isWebUrl(selectedFile)) ||
            !isAcceptedFileWithHttp(selectedFile, acceptedExtensions)
          "
          class="btn-primary"
        >
          <ArrowRightCircle v-if="!isLoading" class="h-4 w-4 mr-2" />
          <LoadingIcon v-else class="h-4 w-4 mr-2" />
          {{ isLoading ? "Loading..." : "Next" }}
        </button>
      </FileSelector>
    </div>

    <!-- History Section -->
    <div class="flex-1 overflow-hidden">
      <History @select="open" />
    </div>
  </div>
</template>
