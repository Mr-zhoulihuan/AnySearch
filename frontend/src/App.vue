<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import AppHeader from './components/AppHeader.vue'
import StatusBar from './components/StatusBar.vue'
import SearchView from './views/SearchView.vue'
import IndexView from './views/IndexView.vue'
import SettingsView from './views/SettingsView.vue'
import { getIndexStats, getSettings, pauseIndexing, rebuildIndex, resetIndexState, resumeIndexing, saveSettings, search, startIndex, updateIndexingMode } from './services/backend'
import type { IndexStats, SearchFilters, SearchRequest, SearchResponse, Settings } from './types'
import { EventsOn } from '../wailsjs/runtime/runtime'

const currentView = ref<'search' | 'index' | 'settings'>('search')
const query = ref('AnySearch')
const loading = ref(false)
const filters = ref<SearchFilters>({
  type: 'all',
  ext: '',
  sort: 'score',
})

const stats = ref<IndexStats>({
  ready: false,
  status: 'Loading',
  watcherStatus: 'Loading',
  progress: 0,
  lastEvent: '',
  message: '',
  scannedCount: 0,
  scanElapsedMs: 0,
  initialScan: false,
  paused: false,
  backgroundMode: true,
  priority: 'normal',
  indexedFiles: 0,
  indexedFolders: 0,
  roots: [],
})

const settings = ref<Settings>({
  theme: 'system',
  language: 'zh-CN',
  runInBackground: true,
  launchAtStartup: false,
  indexInBackground: true,
  enableRealtime: true,
  preferUSNOnWindows: true,
  indexPriority: 'normal',
  indexRoots: [],
  excludePaths: [],
  resultLimit: 200,
  debounceMs: 160,
})

const response = ref<SearchResponse>({
  query: '',
  total: 0,
  elapsedMs: 0,
  items: [],
  indexedFiles: 0,
  status: 'Loading',
})

const watcherStatus = computed(() => stats.value.watcherStatus || 'Unknown')
function emptyStats(): IndexStats {
  return {
    ready: false,
    status: 'Resetting',
    watcherStatus: 'Planned',
    progress: 0,
    lastEvent: '',
    message: '正在重置索引配置并清理旧状态',
    scannedCount: 0,
    scanElapsedMs: 0,
    initialScan: true,
    paused: false,
    backgroundMode: settings.value.indexInBackground,
    priority: settings.value.indexPriority,
    indexedFiles: 0,
    indexedFolders: 0,
    roots: [],
  }
}

function normalizeStats(nextStats: IndexStats): IndexStats {
  if (nextStats.status === 'Ready' && nextStats.progress < 100) {
    return {
      ...nextStats,
      progress: 100,
      message: '索引已就绪',
    }
  }
  return nextStats
}

async function loadBootstrapData() {
  const [nextStats, nextSettings] = await Promise.all([getIndexStats(), getSettings()])
  stats.value = normalizeStats(nextStats)
  settings.value = nextSettings
}

async function refreshStatsSnapshot() {
  stats.value = normalizeStats(await getIndexStats())
}

async function runSearch() {
  loading.value = true
  try {
    const request: SearchRequest = {
      query: query.value,
      limit: settings.value.resultLimit,
      offset: 0,
      type: filters.value.type,
      ext: filters.value.ext,
      sort: filters.value.sort,
    }
    response.value = await search(request)
  } finally {
    loading.value = false
  }
}

async function handleRebuild(path = '') {
  await rebuildIndex(path)
  await refreshStatsSnapshot()
}

async function handleStartIndex() {
  await startIndex(settings.value.indexRoots)
  await refreshStatsSnapshot()
}

async function handleSaveSettings(nextSettings: Settings) {
  settings.value = nextSettings
  await saveSettings(nextSettings)
  await updateIndexingMode(nextSettings.indexInBackground, nextSettings.indexPriority)
  await refreshStatsSnapshot()
}

function handleUpdateFilters(nextFilters: SearchFilters) {
  filters.value = nextFilters
  scheduleSearch(false)
}

async function handlePauseIndexing() {
  await pauseIndexing()
  await refreshStatsSnapshot()
}

async function handleResumeIndexing() {
  await resumeIndexing()
  await refreshStatsSnapshot()
}

async function handleUpdateIndexingMode(payload: { background: boolean; priority: 'low' | 'normal' | 'high' }) {
  await updateIndexingMode(payload.background, payload.priority)
  await refreshStatsSnapshot()
}

async function handleResetIndexState() {
  const confirmed = window.confirm('这会恢复默认索引根路径，并清空旧的索引配置、统计和历史索引数据。是否继续？')
  if (!confirmed) {
    return
  }
  stats.value = emptyStats()
  response.value = {
    ...response.value,
    total: 0,
    items: [],
    indexedFiles: 0,
    status: 'Resetting',
  }
  await resetIndexState()
  await loadBootstrapData()
}

let searchTimer: ReturnType<typeof setTimeout> | null = null

function scheduleSearch(immediate = false) {
  if (searchTimer) {
    clearTimeout(searchTimer)
    searchTimer = null
  }

  const delay = immediate ? 0 : Math.max(settings.value.debounceMs || 160, 50)
  searchTimer = setTimeout(() => {
    void runSearch()
  }, delay)
}

watch(
  () => query.value,
  () => {
    if (currentView.value !== 'search') {
      return
    }
    scheduleSearch(false)
  }
)

watch(
  () => currentView.value,
  (view) => {
    if (view === 'search') {
      scheduleSearch(true)
    }
  }
)

onBeforeUnmount(() => {
  if (searchTimer) {
    clearTimeout(searchTimer)
  }
})

onMounted(async () => {
  EventsOn('index:progress', (payload: {
    status?: string
    message?: string
    phase?: string
    current?: number
    total?: number
    progress?: number
    currentPath?: string
    lastEvent?: string
    scannedCount?: number
    scanElapsedMs?: number
  }) => {
    if (!payload || typeof payload !== 'object') {
      return
    }
    if ('roots' in payload || 'indexedFiles' in payload || 'indexedFolders' in payload) {
      stats.value = normalizeStats(payload as IndexStats)
      return
    }
    if ('status' in payload) {
      stats.value = {
        ...stats.value,
        status: payload.status || stats.value.status,
      }
      return
    }
    if ('message' in payload) {
      const progress = typeof payload.progress === 'number'
        ? payload.progress
        : payload.phase === 'build:ready'
        ? 100
        : payload.phase === 'persist:start'
          ? 97
          : payload.phase === 'persist:done'
            ? 99
        : payload.total && payload.current
          ? Math.min(95, Math.max(10, Math.round((payload.current / payload.total) * 100)))
          : stats.value.progress
      stats.value = {
        ...stats.value,
        progress,
        lastEvent: payload.lastEvent || payload.currentPath || stats.value.lastEvent,
        message: payload.message || stats.value.message,
        scannedCount: typeof payload.scannedCount === 'number' ? payload.scannedCount : stats.value.scannedCount,
        scanElapsedMs: typeof payload.scanElapsedMs === 'number' ? payload.scanElapsedMs : stats.value.scanElapsedMs,
      }
      if ((payload.phase === 'root:done' || payload.phase === 'persist:done' || payload.phase === 'build:ready') && currentView.value === 'search' && query.value.trim()) {
        scheduleSearch(true)
      }
    }
  })

  EventsOn('index:ready', (payload: IndexStats) => {
    if (payload) {
      stats.value = normalizeStats(payload)
    }
    void refreshStatsSnapshot()
  })

  EventsOn('index:error', async () => {
    await refreshStatsSnapshot()
  })

  EventsOn('watcher:status', (payload: { status?: string; lastEvent?: string }) => {
    stats.value = {
      ...stats.value,
      watcherStatus: payload.status || stats.value.watcherStatus,
      lastEvent: payload.lastEvent || stats.value.lastEvent,
    }
  })

  await loadBootstrapData()
  await runSearch()
})
</script>

<template>
  <div class="app-shell">
    <AppHeader
      :current-view="currentView"
      :filters="filters"
      @change-view="currentView = $event"
      @update-filters="handleUpdateFilters"
    />

    <main class="main-content">
      <SearchView
        v-if="currentView === 'search'"
        v-model:query="query"
        :loading="loading"
        :response="response"
        @search="scheduleSearch(true)"
      />

      <IndexView
        v-else-if="currentView === 'index'"
        :stats="stats"
        @rebuild-root="handleRebuild"
        @pause-indexing="handlePauseIndexing"
        @resume-indexing="handleResumeIndexing"
        @reset-index-state="handleResetIndexState"
        @start-index="handleStartIndex"
        @update-mode="handleUpdateIndexingMode"
      />

      <SettingsView
        v-else
        :settings="settings"
        @save="handleSaveSettings"
      />
    </main>

    <StatusBar
      :total="response.total"
      :indexed-files="stats.indexedFiles"
      :elapsed-ms="response.elapsedMs"
      :status="stats.status"
      :watcher-status="watcherStatus"
    />
  </div>
</template>
