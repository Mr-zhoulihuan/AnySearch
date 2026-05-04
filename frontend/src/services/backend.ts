import type { IndexStats, SearchRequest, SearchResponse, Settings } from '../types'

const fallbackSettings: Settings = {
  theme: 'system',
  language: 'zh-CN',
  runInBackground: true,
  launchAtStartup: false,
  indexInBackground: true,
  enableRealtime: true,
  preferUSNOnWindows: true,
  indexPriority: 'normal',
  indexRoots: ['D:\\soft\\everything\\code\\AnySearch', '/home/demo/AnySearch'],
  excludePaths: ['D:\\soft\\everything\\code\\AnySearch\\build'],
  resultLimit: 200,
  debounceMs: 160,
}

const fallbackStats: IndexStats = {
  ready: true,
  status: 'Ready',
  watcherStatus: 'Watching',
  progress: 100,
  lastEvent: '初始化完成',
  message: '索引已就绪',
  scannedCount: 1316998,
  scanElapsedMs: 48250,
  initialScan: false,
  paused: false,
  backgroundMode: true,
  priority: 'normal',
  indexedFiles: 1234567,
  indexedFolders: 82431,
  roots: [
    {
      rootPath: 'D:\\soft\\everything\\code\\AnySearch',
      platform: 'windows',
      fileCount: 2312,
      lastUpdated: '2026-05-03 21:30:00',
      status: 'Ready',
      watcherState: 'Watching',
    },
    {
      rootPath: '/home/demo/AnySearch',
      platform: 'linux',
      fileCount: 98124,
      lastUpdated: '2026-05-03 21:30:00',
      status: 'Ready',
      watcherState: 'Watching',
    },
  ],
}

const fallbackSearch = (query: string): SearchResponse => ({
  query,
  total: 2,
  elapsedMs: 6,
  indexedFiles: fallbackStats.indexedFiles,
  status: 'Ready',
  items: [
    {
      id: 1,
      parentId: 0,
      name: '技术方案.md',
      path: 'D:\\soft\\everything\\code\\AnySearch\\doc',
      fullPath: 'D:\\soft\\everything\\code\\AnySearch\\doc\\技术方案.md',
      ext: 'md',
      isDir: false,
      size: 18234,
      modTime: Date.now(),
      platform: 'windows',
      rootPath: 'D:\\soft\\everything\\code\\AnySearch',
      score: 100,
    },
    {
      id: 2,
      parentId: 0,
      name: 'UI设计.md',
      path: 'D:\\soft\\everything\\code\\AnySearch\\doc',
      fullPath: 'D:\\soft\\everything\\code\\AnySearch\\doc\\UI设计.md',
      ext: 'md',
      isDir: false,
      size: 16520,
      modTime: Date.now(),
      platform: 'windows',
      rootPath: 'D:\\soft\\everything\\code\\AnySearch',
      score: 96,
    },
  ],
})

function appBinding() {
  return window.go?.main?.App
}

export async function getIndexStats(): Promise<IndexStats> {
  const app = appBinding()
  if (!app?.GetIndexStats) {
    return fallbackStats
  }
  return app.GetIndexStats()
}

export async function getSettings(): Promise<Settings> {
  const app = appBinding()
  if (!app?.GetSettings) {
    return fallbackSettings
  }
  return app.GetSettings()
}

export async function saveSettings(settings: Settings): Promise<void> {
  const app = appBinding()
  if (!app?.SaveSettings) {
    return
  }
  return app.SaveSettings(settings)
}

export async function search(request: SearchRequest): Promise<SearchResponse> {
  const app = appBinding()
  if (!app?.SearchAdvanced) {
    return fallbackSearch(request.query)
  }
  return app.SearchAdvanced(request)
}

export async function startIndex(paths: string[]): Promise<void> {
  const app = appBinding()
  if (!app?.StartIndex) {
    return
  }
  return app.StartIndex(paths)
}

export async function rebuildIndex(path: string): Promise<void> {
  const app = appBinding()
  if (!app?.RebuildIndex) {
    return
  }
  return app.RebuildIndex(path)
}

export async function pauseIndexing(): Promise<void> {
  const app = appBinding()
  if (!app?.PauseIndexing) {
    return
  }
  return app.PauseIndexing()
}

export async function resumeIndexing(): Promise<void> {
  const app = appBinding()
  if (!app?.ResumeIndexing) {
    return
  }
  return app.ResumeIndexing()
}

export async function updateIndexingMode(background: boolean, priority: string): Promise<void> {
  const app = appBinding()
  if (!app?.UpdateIndexingMode) {
    return
  }
  return app.UpdateIndexingMode(background, priority)
}

export async function resetIndexState(): Promise<void> {
  const app = appBinding()
  if (!app?.ResetIndexState) {
    return
  }
  return app.ResetIndexState()
}
