# AnySearch

English version. 中文默认文档�?[README.md](./README.md).

`AnySearch` is a desktop local file search prototype built with `Go + Wails + Vue 3 + TypeScript`. The project targets `Windows` and `Linux`, aiming to provide a fast desktop-style search experience while keeping the indexing engine, query layer, storage layer, and UI clearly separated for long-term evolution.

## Goals

- Build local file indexes quickly
- Persist indexes so the app does not rebuild everything on every restart
- Provide responsive search feedback
- Visualize indexing progress, elapsed time, current path, and root status
- Keep the architecture extensible for richer query syntax and platform features

## Current Features

- Search files, folders, and paths
- Filter by type, extension, and sort order
- Show result count and query elapsed time
- Support Chinese keyword search
- Manage index roots
- Display indexing progress, scan elapsed time, current path, and root states
- Prefer `USN/MFT` indexing on Windows
- Reuse persisted indexes after restart
- Support runtime incremental index synchronization
- Use a frameless Wails window with custom title-bar controls

## Technical Overview

### Layered Architecture

- `frontend`
  - UI built with `Vue 3 + TypeScript`
  - Search page, index management page, settings page, status bar, and header
- `app.go / main.go`
  - Wails app entry and frontend-backend binding
- `internal/app`
  - Runtime orchestration, state management, and event emission
- `internal/core/indexer`
  - Full indexing, platform-specific branches, progress events, and sync logic
- `internal/core/query`
  - Query execution, candidate filtering, search-index loading and refresh
- `internal/core/store`
  - Persistent storage powered by `bbolt`
- `internal/core/watcher`
  - File watching and change event integration
- `internal/core/platform/windows`
  - Windows volume, USN Journal, and MFT related implementation

### Main Flow

1. Load local settings and persisted indexes at startup
2. Prefer `USN/MFT` indexing and sync on Windows
3. Store file metadata in `bbolt`
4. Use persisted search indexes for fast lookup when available
5. Let file watchers trigger incremental synchronization at runtime
6. Push indexing states and progress to the frontend through Wails events

### Stack

- Backend: `Go 1.23`, `Wails v2.12.0`, `bbolt`, `fsnotify`
- Frontend: `Vue 3`, `TypeScript`, `Vite`
- Desktop shell: `Wails`

## Screenshots

### 1. Default Search Page

The app opens on the search page by default, with navigation tabs and desktop-style window controls.

![Default search page](./doc/img/Snipaste_2026-05-04_12-06-26.png)

### 2. Search Result List

Typing a keyword shows the total number of matches and a table-based result list.

![Search result list](./doc/img/Snipaste_2026-05-04_12-07-06.png)

### 3. Filter Panel

The filter panel supports type, extension, and sort options.

![Filter panel](./doc/img/Snipaste_2026-05-04_12-07-20.png)

### 4. Results and Status Bar

The bottom status bar shows result count, indexed item count, query time, app status, and watcher status.

![Results and status bar](./doc/img/Snipaste_2026-05-04_12-07-45.png)

### 5. Index Management Page

This page shows indexed roots, file counts, last update time, state, and watcher information.

![Index management page](./doc/img/Snipaste_2026-05-04_12-08-14.png)

### 6. Settings Page

The settings page includes options for background indexing, realtime watching, Windows USN preference, result limit, and debounce timing.

![Settings page](./doc/img/Snipaste_2026-05-04_12-08-29.png)

### 7. Index Roots and Exclude Paths

The lower part of the settings page displays configured index roots and exclude paths.

![Index roots and exclude paths](./doc/img/Snipaste_2026-05-04_12-08-49.png)

### 8. Query Elapsed Time

The search result header shows both total matches and formatted query elapsed time.

![Query elapsed time](./doc/img/Snipaste_2026-05-04_12-12-16.png)

### 9. Chinese Search Example

The current implementation also supports Chinese keyword search.

![Chinese search example](./doc/img/Snipaste_2026-05-04_12-12-51.png)

## Project Structure

```text
AnySearch/
├─ app.go
├─ main.go
├─ wails.json
├─ frontend/
�? ├─ src/
�? �? ├─ components/
�? �? ├─ services/
�? �? ├─ views/
�? �? ├─ App.vue
�? �? └─ main.ts
�? └─ wailsjs/
├─ internal/
�? ├─ app/
�? └─ core/
�?    ├─ indexer/
�?    ├─ model/
�?    ├─ platform/
�?    ├─ query/
�?    ├─ store/
�?    └─ watcher/
└─ doc/
   ├─ img/
   ├─ UI设计.md
   └─ 技术方�?md
```

## Local Development

### Requirements

- `Go 1.23+`
- `Node.js + npm`
- `Wails CLI`

### Development

```bash
wails dev
```

### Frontend Build

```bash
cd frontend
npm install
npm run build
```

### Backend Build

```bash
go build ./...
```

### Desktop Build

```bash
wails build
```

## Platform Notes

### Windows

- Prefers `NTFS USN/MFT`
- For first fast indexing, running as administrator is recommended
- Supports watcher-driven incremental sync while the app is running

### Linux

- Uses scan + `fsnotify`
- Best suited to directories accessible to the current user

## Related Docs

- Technical design: [doc/技术方�?md](./doc/技术方�?md)
- UI design: [doc/UI设计.md](./doc/UI设计.md)
- Chinese README: [README.md](./README.md)

## Project Positioning

`AnySearch` is currently positioned as a maintainable and extensible desktop search prototype instead of a strict clone of `Everything`. It already provides a solid foundation:

- searchable
- persistent
- observable during indexing
- incrementally synchronizable
- extensible toward better performance and richer query capabilities
