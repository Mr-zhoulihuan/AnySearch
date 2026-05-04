/// <reference types="vite/client" />

declare module '*.vue' {
    import type {DefineComponent} from 'vue'
    const component: DefineComponent<{}, {}, any>
    export default component
}

declare global {
    interface Window {
        go?: {
            main?: {
                App?: {
                    Search(query: string, limit: number, offset: number): Promise<import('./types').SearchResponse>
                    SearchAdvanced(request: import('./types').SearchRequest): Promise<import('./types').SearchResponse>
                    GetIndexStats(): Promise<import('./types').IndexStats>
                    GetSettings(): Promise<import('./types').Settings>
                    SaveSettings(settings: import('./types').Settings): Promise<void>
                    StartIndex(paths: string[]): Promise<void>
                    RebuildIndex(path: string): Promise<void>
                    PauseIndexing(): Promise<void>
                    ResumeIndexing(): Promise<void>
                    UpdateIndexingMode(background: boolean, priority: string): Promise<void>
                    ResetIndexState(): Promise<void>
                }
            }
        }
    }
}

export {}
