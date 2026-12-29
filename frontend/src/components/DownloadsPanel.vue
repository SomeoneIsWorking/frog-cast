<template>
  <div
    class="fixed inset-0 z-40"
    :class="{ 'pointer-events-none': !modelValue }"
    aria-hidden="false"
  >
    <transition name="backdrop">
      <div
        v-if="modelValue"
        class="absolute inset-0 bg-black/50 dark:bg-black/60 pointer-events-auto"
        @click="modelValue = false"
      ></div>
    </transition>

    <transition name="slide">
      <aside
        v-if="modelValue"
        class="absolute right-0 top-0 bottom-0 w-96 bg-white dark:bg-slate-800 text-slate-900 dark:text-slate-100 shadow-lg p-4 overflow-auto pointer-events-auto"
      >
        <h3 class="text-lg font-semibold mb-4">Downloads</h3>

        <!-- Torrents (from the active remote source's qBittorrent) -->
        <div v-if="torrents.length" class="mb-5">
          <div class="text-xs uppercase tracking-wider text-gray-500 mb-2">
            Torrents — {{ libraryStore.browseSource.name }}
          </div>
          <div
            v-for="t in torrents"
            :key="t.hash"
            class="mb-3 bg-gray-100 dark:bg-slate-900/60 rounded-lg p-2"
          >
            <div class="flex items-center justify-between gap-2 mb-1">
              <span class="text-sm truncate flex-1" :title="t.name">{{ t.name }}</span>
              <span class="text-xs text-gray-500 whitespace-nowrap">
                {{ (t.progress * 100).toFixed(1) }}%
              </span>
              <button
                @click="removeTorrent(t)"
                class="text-red-500 hover:text-red-400 shrink-0"
                title="Delete"
              >
                <Trash2 class="w-4 h-4" />
              </button>
            </div>
            <div class="h-1.5 rounded-full bg-gray-300 dark:bg-slate-700 overflow-hidden">
              <div
                class="h-full bg-gradient-to-r from-blue-500 to-purple-500"
                :style="{ width: `${Math.min(100, t.progress * 100)}%` }"
              />
            </div>
            <div class="flex items-center gap-3 mt-1 text-xs text-gray-500">
              <span class="capitalize">{{ t.state }}</span>
              <span>↓ {{ formatBytes(t.dlspeed) }}/s</span>
              <span class="ml-auto">{{ formatBytes(t.size) }}</span>
            </div>
          </div>
        </div>

        <div
          class="text-xs uppercase tracking-wider text-gray-500 mb-2 flex justify-between"
        >
          <span>Films — {{ source.name }}</span>
          <span v-if="films.length">{{ formatBytes(totalSize) }}</span>
        </div>
        <p v-if="error" class="text-sm text-red-500">{{ error }}</p>
        <p v-else-if="isLoaded && !films.length" class="text-sm text-gray-500">
          No downloaded films
        </p>
        <ul>
          <li
            v-for="film in films"
            :key="film.url"
            class="mb-4 border-b pb-2 flex flex-col gap-2"
          >
            <div class="min-w-0">
              <div class="text-sm font-medium truncate" :title="film.url">
                {{ film.title || film.url }}
              </div>
              <div class="text-xs text-gray-500">
                {{ formatBytes(film.size) }} • {{ stateLabel(film) }}
              </div>
            </div>

            <ProgressBar
              v-if="film.status !== 'COMPLETED'"
              :progress="film.done"
              :total="film.total"
            />

            <div class="flex gap-2">
              <button
                @click="cast(film)"
                :disabled="busy !== null"
                class="btn-primary text-sm"
              >
                <Play class="w-4 h-4" /> Cast
              </button>
              <button
                v-if="film.status === 'INPROGRESS'"
                @click="setDownload(film, false)"
                :disabled="busy !== null"
                class="btn-secondary text-sm"
              >
                <Square class="w-4 h-4" /> Stop
              </button>
              <button
                v-else-if="film.status !== 'COMPLETED'"
                @click="setDownload(film, true)"
                :disabled="busy !== null"
                class="btn-secondary text-sm"
              >
                <Download class="w-4 h-4" /> Continue
              </button>
              <button
                @click="remove(film)"
                :disabled="busy !== null || film.casting"
                :title="film.casting ? 'Being cast' : 'Delete'"
                class="btn-danger text-sm ml-auto"
              >
                <Trash2 class="w-4 h-4" />
              </button>
            </div>
          </li>
        </ul>
      </aside>
    </transition>
  </div>
</template>

<script lang="ts" setup>
import { computed, onUnmounted, ref, watch } from "vue";
import { useToast } from "vue-toastification";
import { useCastStore } from "@/stores/cast";
import { useLibraryStore } from "@/stores/library";
import { useConfirm } from "@/composables/useConfirm";
import { instanceService } from "@/services/instance";
import { formatBytes } from "@/utils/format";
import { castapi } from "../../wailsjs/go/models";
import ProgressBar from "./ProgressBar.vue";
import { Download, Play, Square, Trash2 } from "lucide-vue-next";

const castStore = useCastStore();
const libraryStore = useLibraryStore();
const toast = useToast();
const { confirm } = useConfirm();
const modelValue = defineModel<boolean>();
const emit = defineEmits<{ options: [] }>();

// Every film on the chosen instance's disk, polled while the panel is open.
const source = computed(() => libraryStore.browseSource);
const films = ref<castapi.Film[]>([]);
const isLoaded = ref(false);
const error = ref("");
const busy = ref<string | null>(null);
const totalSize = computed(() => films.value.reduce((n, f) => n + f.size, 0));
let timer: number | undefined;

const load = async () => {
  const s = source.value;
  try {
    const items = await instanceService.films(s);
    if (source.value.base !== s.base) return;
    films.value = items;
    error.value = "";
  } catch (e) {
    if (source.value.base === s.base) error.value = String(e);
  }
  isLoaded.value = true;
};

watch(
  [modelValue, source],
  ([open]) => {
    window.clearInterval(timer);
    timer = undefined;
    films.value = [];
    isLoaded.value = false;
    if (!open) return;
    load();
    timer = window.setInterval(load, 2000);
  },
  { immediate: true }
);
onUnmounted(() => window.clearInterval(timer));

const run = async (film: castapi.Film, action: () => Promise<void>) => {
  busy.value = film.url;
  try {
    await action();
  } catch (e) {
    toast.error(String(e));
  } finally {
    busy.value = null;
  }
};

const cast = (film: castapi.Film) => {
  if (source.value.kind === "local" && !castStore.selectedDevice) {
    toast.warning("Select a device in the Devices tab first.");
    return;
  }
  return run(film, async () => {
    await castStore.prepare(film.url, source.value, film);
    modelValue.value = false;
    emit("options");
  });
};

const setDownload = (film: castapi.Film, start: boolean) =>
  run(film, async () => {
    await instanceService.setFilmDownload(source.value, film.url, start);
    await load();
  });

const remove = (film: castapi.Film) => {
  const s = source.value;
  return confirm({
    title: "Delete Film",
    message: `Delete ${film.title || film.url} (${formatBytes(film.size)}) from ${s.name}?`,
    confirmText: "Delete",
    cancelText: "Cancel",
    variant: "danger",
    onConfirm: async () => {
      await instanceService.deleteFilm(s, film.url);
      await load();
    },
  });
};

const stateLabel = (film: castapi.Film) => {
  const percent = film.total
    ? `${Math.floor((film.done / film.total) * 100)}%`
    : "0%";
  const state =
    {
      INPROGRESS: `downloading, ${percent}`,
      COMPLETED: "complete",
      ERROR: `failed at ${percent}`,
    }[film.status] ?? `partly downloaded, ${percent}`;
  return film.casting ? `${state} • being cast` : state;
};

const removeTorrent = (t: castapi.TorrentStatus) => {
  const s = source.value;
  return confirm({
    title: "Delete Torrent",
    message: `Remove ${t.name} from ${s.name}? Its files can stay or be deleted too.`,
    confirmText: "Delete Files Too",
    alternative: {
      text: "Keep Files",
      onConfirm: () => libraryStore.deleteTorrent(s, t.hash, false),
    },
    cancelText: "Cancel",
    variant: "danger",
    onConfirm: () => libraryStore.deleteTorrent(s, t.hash, true),
  });
};

const torrents = computed(() => libraryStore.torrents);
</script>

<style scoped>
.backdrop-enter-active,
.backdrop-leave-active {
  transition: opacity 200ms ease;
}
.backdrop-enter-from,
.backdrop-leave-to {
  opacity: 0;
}
.backdrop-enter-to,
.backdrop-leave-from {
  opacity: 1;
}

.slide-enter-active,
.slide-leave-active {
  transition: transform 250ms ease;
}
.slide-enter-from,
.slide-leave-to {
  transform: translateX(100%);
}
.slide-enter-to,
.slide-leave-from {
  transform: translateX(0);
}
</style>
