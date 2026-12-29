<script setup lang="ts">
import { Monitor, Radio, RefreshCw } from "lucide-vue-next";
import { useLibraryStore } from "@/stores/library";

const libraryStore = useLibraryStore();
</script>

<template>
  <!-- The instance the whole app shows and casts from -->
  <div class="flex items-center gap-2 flex-wrap">
    <span class="text-xs text-gray-500 uppercase tracking-wider mr-1"
      >Instance</span
    >
    <button
      v-for="src in libraryStore.sources"
      :key="src.base"
      @click="libraryStore.selectSource(src)"
      class="text-xs px-3 py-1.5 rounded-full border transition-colors"
      :class="
        libraryStore.browseSource.base === src.base
          ? 'bg-blue-600/40 border-blue-500 text-white'
          : 'bg-gray-800 border-gray-700 text-gray-300 hover:bg-gray-700'
      "
      :title="src.base || src.name"
    >
      <component
        :is="src.kind === 'remote' ? Radio : Monitor"
        class="w-3.5 h-3.5 inline mr-1 -mt-0.5"
      />
      {{ src.name }}{{ src.base && libraryStore.pairingWith === src.base ? " · waiting to be allowed" : "" }}
    </button>
    <button
      @click="libraryStore.discoverSources()"
      class="text-xs p-1.5 rounded-full bg-gray-800 border border-gray-700 hover:bg-gray-700"
      :disabled="libraryStore.isDiscoveringSources"
      title="Search for instances"
    >
      <RefreshCw
        class="w-3.5 h-3.5"
        :class="{ 'animate-spin': libraryStore.isDiscoveringSources }"
      />
    </button>
  </div>
</template>
