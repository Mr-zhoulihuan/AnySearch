# AnySearch

默认文档为中文。For English, see [README.en.md](./README.en.md).

`AnySearch` 是一个基�?`Go + Wails + Vue 3 + TypeScript` 构建的桌面本地搜索工具原型，目标是在 `Windows` �?`Linux` 上提供接近桌面搜索工具的快速检索体验，同时保持后端索引内核与前端界面的清晰分层，便于持续演进�?

## 项目目标

- 快速建立本地文件索�?
- 支持索引持久化，避免每次重启都重新全量构�?
- 支持搜索结果即时反馈
- 支持索引状态可视化、暂停、恢复、重�?
- 支持后续扩展更多搜索语法、过滤器和平台能�?

## 当前功能

- 搜索文件、文件夹和路�?
- 支持类型、扩展名、排序筛�?
- 显示搜索命中总数与查询耗时
- 支持中文关键词搜�?
- 支持索引根目录管�?
- 支持索引进度、扫描耗时、当前路径和根目录状态展�?
- 支持 Windows 下优先使�?`USN/MFT` 建立索引
- 支持索引持久化与应用重启后复用已有索�?
- 支持运行期增量同步索�?
- 支持自定义无边框窗口和桌面化标题栏操�?

## 技术方案概�?

### 分层结构

- `frontend`
  - `Vue 3 + TypeScript` 界面�?
  - 搜索页、索引管理页、设置页、状态栏、标题栏组件
- `app.go / main.go`
  - Wails 应用入口与前后端绑定�?
- `internal/app`
  - 运行时服务编排、状态管理、事件推�?
- `internal/core/indexer`
  - 全量索引、平台分支、进度事件、增量同步调�?
- `internal/core/query`
  - 查询执行、候选集过滤、搜索索引加载与刷新
- `internal/core/store`
  - `bbolt` 持久化存�?
- `internal/core/watcher`
  - 文件系统监听与变更事件接�?
- `internal/core/platform/windows`
  - Windows 卷、USN Journal、MFT 枚举相关实现

### 核心流程

1. 启动时加载本地配置和已有索引
2. Windows 下优先尝�?`USN/MFT` 建立或同步索�?
3. 将文件元数据写入 `bbolt`
4. 查询时优先走已持久化搜索索引
5. 运行期间�?watcher 触发增量同步
6. 前端通过 Wails 事件实时接收索引状态与构建进度

### 技术栈

- 后端: `Go 1.23`, `Wails v2.12.0`, `bbolt`, `fsnotify`
- 前端: `Vue 3`, `TypeScript`, `Vite`
- 桌面封装: `Wails`

## 界面预览

### 1. 默认搜索�?

应用启动后默认进入搜索页，顶部包含搜索、索引管理、设置入口以及窗口控制按钮�?

![默认搜索页](./doc/img/Snipaste_2026-05-04_12-06-26.png)

### 2. 搜索结果列表

输入关键词后显示命中总数、表格化结果列表和基础文件信息�?

![搜索结果列表](./doc/img/Snipaste_2026-05-04_12-07-06.png)

### 3. 筛选器面板

支持按类型、扩展名和排序方式筛选结果�?

![筛选器面板](./doc/img/Snipaste_2026-05-04_12-07-20.png)

### 4. 搜索结果与状态栏

结果区底部状态栏可显示命中数量、已索引项数、查询耗时、整体状态和 watcher 状态�?

![结果区与状态栏](./doc/img/Snipaste_2026-05-04_12-07-45.png)

### 5. 索引管理�?

展示各索引根目录的文件数、最近更新时间、状态和监听信息，并支持单根重建�?

![索引管理页](./doc/img/Snipaste_2026-05-04_12-08-14.png)

### 6. 设置�?

可调整后台索引、实时监听、Windows 优先 USN、结果数量上限和输入去抖动等参数�?

![设置页](./doc/img/Snipaste_2026-05-04_12-08-29.png)

### 7. 索引根目录与排除路径

设置页下方展示当前索引根目录和排除路径配置�?

![索引根目录与排除路径](./doc/img/Snipaste_2026-05-04_12-08-49.png)

### 8. 查询耗时展示

搜索结果页右上角显示命中数量和格式化后的查询耗时�?

![查询耗时展示](./doc/img/Snipaste_2026-05-04_12-12-16.png)

### 9. 中文搜索示例

支持中文关键词搜索与结果展示�?

![中文搜索示例](./doc/img/Snipaste_2026-05-04_12-12-51.png)

## 项目结构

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

## 本地开�?

### 环境要求

- `Go 1.23+`
- `Node.js + npm`
- `Wails CLI`

### 开发命�?

```bash
wails dev
```

### 前端构建

```bash
cd frontend
npm install
npm run build
```

### 后端编译

```bash
go build ./...
```

### 打包桌面应用

```bash
wails build
```

## 平台说明

### Windows

- 优先使用 `NTFS USN/MFT`
- 首次快速索引建议以管理员权限运�?
- 运行中支�?watcher 驱动的增量同�?

### Linux

- 以扫�?+ `fsnotify` 为主
- 适合当前用户有权限访问的目录范围

## 相关文档

- 技术方�? [doc/技术方�?md](./doc/技术方�?md)
- UI 设计: [doc/UI设计.md](./doc/UI设计.md)
- English README: [README.en.md](./README.en.md)

## 当前定位

`AnySearch` 当前更偏向一个可持续演进的桌面搜索原型，而不是机械复�?`Everything`。它已经具备以下基础能力�?

- 可搜�?
- 可持久化
- 可观察索引状�?
- 可增量同�?
- 可继续围绕性能、搜索语法和平台能力扩展
