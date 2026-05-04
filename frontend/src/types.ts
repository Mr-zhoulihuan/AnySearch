export interface FileEntry {
  id: number
  parentId: number
  name: string
  path: string
  fullPath: string
  ext: string
  isDir: boolean
  size: number
  modTime: number
  platform: string
  rootPath: string
  score: number
}

export interface RootState {
  rootPath: string
  platform: string
  fileCount: number
  lastUpdated: string
  status: string
  watcherState: string
}

export interface IndexStats {
  ready: boolean
  status: string
  watcherStatus: string
  progress: number
  lastEvent: string
  message: string
  scannedCount: number
  scanElapsedMs: number
  initialScan: boolean
  paused: boolean
  backgroundMode: boolean
  priority: 'low' | 'normal' | 'high'
  indexedFiles: number
  indexedFolders: number
  roots: RootState[]
}

export interface SearchResponse {
  query: string
  total: number
  elapsedMs: number
  items: FileEntry[]
  indexedFiles: number
  status: string
}

export interface SearchRequest {
  query: string
  limit: number
  offset: number
  type: 'all' | 'file' | 'dir'
  ext: string
  sort: 'score' | 'name' | 'modTime' | 'size'
}

export interface Settings {
  theme: string
  language: string
  runInBackground: boolean
  launchAtStartup: boolean
  indexInBackground: boolean
  enableRealtime: boolean
  preferUSNOnWindows: boolean
  indexPriority: 'low' | 'normal' | 'high'
  indexRoots: string[]
  excludePaths: string[]
  resultLimit: number
  debounceMs: number
}

export interface SearchFilters {
  type: 'all' | 'file' | 'dir'
  ext: string
  sort: 'score' | 'name' | 'modTime' | 'size'
}
