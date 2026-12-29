<template>
  <div class="setting-item">
    <div class="setting-panel items-start! flex">
      <div v-if="cacheStats" class="grid grid-cols-2 gap-x-6 gap-y-2 mb-3">
        <span class="text-gray-400">Total Cache:</span>
        <span class="text-white font-medium">{{
          formatBytes(cacheStats.total)
        }}</span>
        <span class="text-gray-400">Transcoded:</span>
        <span class="text-white">{{
          formatBytes(cacheStats.transcoded)
        }}</span>
        <span class="text-gray-400">Raw:</span>
        <span class="text-white">{{
          formatBytes(cacheStats.rawSegments)
        }}</span>
        <span class="text-gray-400">Metadata:</span>
        <span class="text-white">{{
          formatBytes(cacheStats.metadata)
        }}</span>
      </div>
      <div class="flex flex-col gap-2">
        <button
          @click="handleDeleteTranscodedCache"
          class="btn-warning btn-sm w-full"
        >
          <Trash2 class="w-4 h-4" />
          Delete Transcoded Cache
          <span v-if="cacheStats" class="text-xs opacity-75 ml-auto"
            >({{ formatBytes(cacheStats.transcoded) }})</span
          >
        </button>
        <button
          @click="handleDeleteAllVideoCache"
          class="btn-warning btn-sm w-full"
        >
          <Trash2 class="w-4 h-4" />
          Delete All Video Cache
          <span v-if="cacheStats" class="text-xs opacity-75 ml-auto"
            >({{
              formatBytes(
                cacheStats.transcoded + cacheStats.rawSegments
              )
            }})</span
          >
        </button>
        <button @click="handleDeleteAllCache" class="btn-danger btn-sm w-full">
          <Trash2 class="w-4 h-4" />
          Delete All Cache
          <span v-if="cacheStats" class="text-xs opacity-75 ml-auto"
            >({{ formatBytes(cacheStats.total) }})</span
          >
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref, watch } from "vue";
import { useConfirm } from "../composables/useConfirm";
import { Trash2 } from "lucide-vue-next";
import { castapi } from "../../wailsjs/go/models";
import { instanceService, type CachePart } from "@/services/instance";
import type { Source } from "@/services/source";
import { formatBytes } from "@/utils/format";

const { confirm } = useConfirm();
const props = defineProps<{ source: Source }>();

const cacheStats = ref<castapi.CacheStats | null>(null);

const loadCacheStats = async () => {
  cacheStats.value = null;
  cacheStats.value = await instanceService.cacheStats(props.source);
};

watch(() => props.source, loadCacheStats);

const clear = (part: CachePart, title: string, message: string, confirmText: string) =>
  confirm({
    title,
    message: `${message} (${props.source.name})`,
    confirmText,
    cancelText: "Cancel",
    variant: "danger",
    onConfirm: async () => {
      cacheStats.value = await instanceService.clearCache(props.source, part);
    },
  });

const handleDeleteAllCache = () =>
  clear(
    "all",
    "Delete All Cache",
    "This will delete all cached files downloaded films included, except the one being cast. Are you sure?",
    "Delete All"
  );

const handleDeleteTranscodedCache = () =>
  clear(
    "transcoded",
    "Delete Transcoded Cache",
    "This will delete only transcoded video segments, keeping raw segments and metadata. Are you sure?",
    "Delete Transcoded"
  );

const handleDeleteAllVideoCache = () =>
  clear(
    "video",
    "Delete All Video Cache",
    "This will delete the video of every downloaded film but keep metadata and extraction data. Are you sure?",
    "Delete Videos"
  );

onMounted(loadCacheStats);
</script>
