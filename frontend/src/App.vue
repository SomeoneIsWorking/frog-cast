<script setup lang="ts">
import { ref, onMounted } from "vue";
import { useCastStore } from "./stores/cast";
import { EventsOn } from "../wailsjs/runtime/runtime";
import DeviceDiscovery from "./components/DeviceDiscovery.vue";
import CastOptions from "./components/CastOptions.vue";
import FileExplorer from "./components/FileExplorer.vue";
import LibraryView from "./components/LibraryView.vue";
import PlaybackControl from "./components/PlaybackControl.vue";
import Settings from "./components/Settings.vue";
import ConfirmModal from "./components/ConfirmModal.vue";
import Footer from "./components/Footer.vue";
import { useConfirm } from "./composables/useConfirm";
import type { Device } from "./services/device";
import { Tv, Video, Play, Settings as SettingsIcon, DownloadIcon, BookOpen } from "lucide-vue-next";
import InstanceBar from "./components/InstanceBar.vue";
import { useLibraryStore } from "./stores/library";
import DownloadsPanel from "./components/DownloadsPanel.vue";

const store = useCastStore();
const libraryStore = useLibraryStore();
const activeTab = ref<"devices" | "files" | "library" | "options">("devices");
const showSettings = ref(false);
const showDownloads = ref(false);
const { confirm, showConfirmModal, confirmOptions, isConfirmLoading } = useConfirm();

// Phones and computers that ask to control this one, answered one by one.
interface PairAsk {
  id: string;
  name: string;
  addr: string;
}
const pairAsks = ref<PairAsk[]>([]);
const showPairAsk = async () => {
  const { AnswerPairing } = await import("../wailsjs/go/main/App");
  const ask = pairAsks.value[0];
  if (!ask) return;
  const allowed = await confirm({
    title: `Allow ${ask.name}?`,
    message: `${ask.name} (${ask.addr}) asks to cast and control Frog Cast on this computer.`,
    confirmText: "Allow",
    cancelText: "Deny",
    variant: "info",
    onConfirm: () => AnswerPairing(ask.id, true),
  });
  // It may have given up meanwhile; then there is nothing to deny.
  if (!allowed && pairAsks.value.some((a) => a.id === ask.id)) {
    await AnswerPairing(ask.id, false);
  }
};
EventsOn("pair:ask", (ask: PairAsk) => {
  pairAsks.value.push(ask);
  if (pairAsks.value.length === 1) showPairAsk();
});
EventsOn("pair:settled", (id: string) => {
  const shown = pairAsks.value[0]?.id === id;
  pairAsks.value = pairAsks.value.filter((a) => a.id !== id);
  if (!shown) return;
  if (showConfirmModal.value && !isConfirmLoading.value) {
    (confirmOptions.value as any)._handleCancel?.();
  }
  setTimeout(showPairAsk, 300);
});

onMounted(async () => {
  store.checkFFmpeg();
  store.discoverDevices();
  await libraryStore.discoverSources();
  await store.chooseCastingInstance();
});

// Without a device: a cast target of the chosen instance was picked.
const selectDevice = (device?: Device) => {
  if (device) store.selectDevice(device);
  activeTab.value = "files";
};
</script>

<template>
  <div
    class="min-h-screen bg-linear-to-br from-gray-900 via-gray-800 to-gray-900 text-white flex flex-col"
  >
    <div class="container mx-auto px-4 py-6 max-w-6xl flex-1 flex flex-col">
      <!-- Header -->
      <header class="px-2">
        <div class="flex items-center justify-between">
          <div>
            <h1
              class="text-4xl font-bold bg-linear-to-r from-blue-400 to-purple-500 bg-clip-text text-transparent"
            >
              Frog Cast
            </h1>
          </div>
          <div class="flex gap-2">
            <button
              @click="showDownloads = true"
              class="btn-icon text-gray-400 hover:text-white"
              title="Downloads"
            >
              <DownloadIcon :size="24" />
            </button>
            <button
              @click="showSettings = true"
              class="btn-icon text-gray-400 hover:text-white"
              title="Settings"
            >
              <SettingsIcon :size="24" />
            </button>
          </div>
        </div>
        <InstanceBar class="mt-4" />
      </header>

      <!-- Playback Control (shown when something is playing) -->
      <PlaybackControl v-if="store.isCasting" class="mt-6" />

      <main class="mt-6">
        <!-- Tab Navigation -->
        <div class="flex gap-2 mb-6 border-b border-gray-700">
          <button
            :class="[
              'px-4 py-2 font-medium transition-all duration-200 border-b-2',
              activeTab === 'devices'
                ? 'border-blue-500 text-blue-400'
                : 'border-transparent text-gray-400 hover:text-gray-200',
            ]"
            @click="activeTab = 'devices'"
          >
            <span class="flex items-center gap-2">
              <Tv :size="18" /> Devices
            </span>
          </button>
          <button
            :class="[
              'px-4 py-2 font-medium transition-all duration-200 border-b-2',
              activeTab === 'files'
                ? 'border-blue-500 text-blue-400'
                : 'border-transparent text-gray-400 hover:text-gray-200',
            ]"
            @click="activeTab = 'files'"
          >
            <span class="flex items-center gap-2">
              <Video :size="18" /> Media Files
            </span>
          </button>
          <button
            :class="[
              'px-4 py-2 font-medium transition-all duration-200 border-b-2',
              activeTab === 'library'
                ? 'border-blue-500 text-blue-400'
                : 'border-transparent text-gray-400 hover:text-gray-200',
            ]"
            @click="activeTab = 'library'"
          >
            <span class="flex items-center gap-2">
              <BookOpen :size="18" /> Library
            </span>
          </button>
          <button
            v-if="store.trackInfo"
            :class="[
              'px-4 py-2 font-medium transition-all duration-200 border-b-2',
              activeTab === 'options'
                ? 'border-blue-500 text-blue-400'
                : 'border-transparent text-gray-400 hover:text-gray-200',
            ]"
            @click="activeTab = 'options'"
          >
            <span class="flex items-center gap-2">
              <Play :size="18" /> Cast Options
            </span>
          </button>
        </div>

        <!-- Device Discovery Tab -->
        <section class="h-full" v-show="activeTab === 'devices'">
          <DeviceDiscovery @select="selectDevice" />
        </section>

        <!-- Media Files Tab -->
        <section class="h-full" v-show="activeTab === 'files'">
          <FileExplorer @options="activeTab = 'options'" />
        </section>

        <!-- Library Tab -->
        <section class="h-full" v-show="activeTab === 'library'">
          <LibraryView @options="activeTab = 'options'" />
        </section>

        <!-- Cast Options Tab -->
        <section class="h-full" v-show="activeTab === 'options'">
          <Suspense>
            <CastOptions />
          </Suspense>
        </section>
      </main>
    </div>

    <!-- Footer -->
    <Footer />

    <!-- Settings Modal -->
    <Settings v-model="showSettings" />

    <DownloadsPanel v-model="showDownloads" @options="activeTab = 'options'" />

    <!-- Global Confirm Modal -->
    <ConfirmModal
      v-model="showConfirmModal"
      :title="confirmOptions.title"
      :message="confirmOptions.message"
      :confirm-text="confirmOptions.confirmText"
      :cancel-text="confirmOptions.cancelText"
      :variant="confirmOptions.variant"
      :loading="isConfirmLoading"
      :alternative-text="confirmOptions.alternative?.text"
      @alternative="(confirmOptions as any)._handleAlternative?.()"
      @confirm="(confirmOptions as any)._handleConfirm?.()"
      @cancel="(confirmOptions as any)._handleCancel?.()"
    />
  </div>
</template>
