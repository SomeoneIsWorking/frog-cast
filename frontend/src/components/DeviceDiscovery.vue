<script setup lang="ts">
import { Device } from "@/services/device";
import { computed, watch } from "vue";
import { useCastStore } from "../stores/cast";
import { useLibraryStore } from "../stores/library";
import { RefreshCw, Cast, Check, Loader2, Network } from "lucide-vue-next";
import { main } from "../../wailsjs/go/models";

const emit = defineEmits<{
  select: [device?: Device];
  discover: [];
}>();

const localDevice = {
  address: "local",
  name: "Local Device",
  type: "Local",
  url: "local",
  host: "local",
} as main.Device;

const store = useCastStore();
const libraryStore = useLibraryStore();

// With another instance chosen, its cast targets are listed: it does the
// casting, so what this computer sees doesn't matter.
const source = computed(() => libraryStore.browseSource);
const isRemote = computed(() => source.value.kind === "remote");
const isLoading = computed(() =>
  isRemote.value ? store.isLoadingTargets : store.isLoading
);
const targets = computed(() =>
  isRemote.value && store.isLoadingTargets ? [] : store.remoteDevices
);
const devices = computed(() =>
  isRemote.value
    ? targets.value.map(
        (d) =>
          ({
            address: d.host === "local" ? "local" : d.host,
            name: d.host === "local" ? `${source.value.name} (no TV)` : d.name,
            type: "Chromecast",
            url: d.host,
            host: d.host,
          }) as main.Device
      )
    : [localDevice, ...store.devices]
);
const isSelected = (device: Device) =>
  isRemote.value
    ? store.remoteTargetHost === device.host
    : store.selectedDevice?.url === device.url;

const search = () =>
  isRemote.value
    ? store.loadRemoteTargets(source.value, true)
    : store.discoverDevices();

watch(source, (s) => {
  if (s.kind === "remote") store.loadRemoteTargets(s);
});

const selectDevice = (device: Device) => {
  if (isRemote.value) {
    store.remoteTargetHost = device.host;
    emit("select");
    return;
  }
  store.selectDevice(device);
  emit("select", device);
};
</script>

<template>
  <div class="device-discovery h-full flex flex-col">
    <div class="flex items-center justify-between mb-4">
      <div></div>
      <button
        @click="search"
        :disabled="isLoading"
        class="btn-primary"
      >
        <RefreshCw :size="18" :class="{ 'animate-spin': isLoading }" />
        {{ isLoading ? "Searching..." : "Scan Network" }}
      </button>
    </div>

    <div class="flex-1 overflow-auto space-y-4">
      <!-- Device List -->
      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <div
          v-for="device in devices"
          :key="device.url"
          @click="selectDevice(device)"
          :class="[
            'device-item',
            {
              'device-item-selected': isSelected(device),
            },
          ]"
        >
          <div class="flex items-center gap-3">
            <div class="p-3 bg-blue-600 rounded-md">
              <Network :size="24" v-if="device.address == 'local'"></Network>
              <Cast :size="24" v-else />
            </div>
            <div class="flex-1 min-w-0">
              <h3 class="font-semibold text-lg truncate">{{ device.name }}</h3>
              <p class="text-sm text-gray-400 truncate" v-if="device.address !== 'local'" >{{ device.type }}</p>
              <p class="text-xs text-gray-500 truncate" v-if="device.address !== 'local'">{{ device.address }}</p>
            </div>
          </div>
          <div v-if="isSelected(device)" class="shrink-0">
            <Check :size="24" class="text-blue-400" />
          </div>
        </div>
      </div>

      <!-- Device Count -->
      <div
        v-if="devices.length > 1 && !isLoading"
        class="text-sm text-gray-500"
      >
        Found {{ devices.length - 1 }} device{{
          devices.length > 2 ? "s" : ""
        }}
      </div>

      <!-- Loading State -->
      <div
        v-if="isLoading"
        class="flex flex-col items-center justify-center py-12"
      >
        <Loader2 :size="48" class="text-blue-400 mb-4 animate-spin" />
        <p class="text-gray-400">Discovering devices...</p>
      </div>

      <!-- Empty State -->
      <div
        v-else-if="devices.length < 2"
        class="flex flex-col items-center justify-center py-12"
      >
        <Cast :size="64" class="text-gray-600 mb-4" />
        <p class="text-gray-400 text-lg mb-2">No devices found</p>
        <p class="text-gray-500 text-sm mb-6">
          The Chromecast has to be on the same network
        </p>
        <button @click="search" class="btn-primary">
          Search for Devices
        </button>
      </div>
    </div>
  </div>
</template>
