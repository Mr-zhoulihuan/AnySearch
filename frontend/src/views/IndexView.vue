<script setup lang="ts">
import type { IndexStats } from '../types'

function formatElapsed(ms: number): string {
  if (!ms || ms < 1000) {
    return `${ms || 0} ms`
  }
  const totalSeconds = Math.floor(ms / 1000)
  const hours = Math.floor(totalSeconds / 3600)
  const minutes = Math.floor((totalSeconds % 3600) / 60)
  const seconds = totalSeconds % 60
  if (hours > 0) {
    return `${hours}h ${minutes}m ${seconds}s`
  }
  if (minutes > 0) {
    return `${minutes}m ${seconds}s`
  }
  return `${seconds}s`
}

defineProps<{
  stats: IndexStats
}>()

defineEmits<{
  (event: 'rebuild-root', value: string): void
  (event: 'start-index'): void
  (event: 'pause-indexing'): void
  (event: 'resume-indexing'): void
  (event: 'reset-index-state'): void
  (event: 'update-mode', value: { background: boolean; priority: 'low' | 'normal' | 'high' }): void
}>()
</script>

<template>
  <section class="page">
    <div class="page-toolbar">
      <div>
        <h2>索引管理</h2>
        <p>查看当前索引根目录、文件数量和监听状态。</p>
      </div>
      <div class="toolbar-actions">
        <button class="ghost-button" @click="$emit('start-index')">新增/启动索引</button>
        <button v-if="!stats.paused" class="ghost-button" @click="$emit('pause-indexing')">暂停索引</button>
        <button v-else class="ghost-button" @click="$emit('resume-indexing')">恢复索引</button>
        <button class="primary-button" @click="$emit('rebuild-root', '')">重建全部</button>
        <button class="danger-button" @click="$emit('reset-index-state')">重置并清理旧状态</button>
      </div>
    </div>

    <div class="summary-grid">
      <div class="summary-card">
        <span>索引状态</span>
        <strong>{{ stats.status }}</strong>
      </div>
      <div class="summary-card">
        <span>监听状态</span>
        <strong>{{ stats.watcherStatus }}</strong>
      </div>
      <div class="summary-card">
        <span>文件数</span>
        <strong>{{ stats.indexedFiles.toLocaleString() }}</strong>
      </div>
      <div class="summary-card">
        <span>目录数</span>
        <strong>{{ stats.indexedFolders.toLocaleString() }}</strong>
      </div>
      <div class="summary-card">
        <span>已扫描项</span>
        <strong>{{ stats.scannedCount.toLocaleString() }}</strong>
      </div>
      <div class="summary-card">
        <span>扫描耗时</span>
        <strong>{{ formatElapsed(stats.scanElapsedMs) }}</strong>
      </div>
    </div>

    <div class="card">
      <div class="mode-row">
        <div>
          <h3>索引模式</h3>
          <p>{{ stats.message || '索引服务已启动' }}</p>
        </div>
        <div class="mode-actions">
          <button class="table-action" @click="$emit('update-mode', { background: !stats.backgroundMode, priority: stats.priority })">
            {{ stats.backgroundMode ? '切到前台索引' : '切到后台索引' }}
          </button>
          <select
            class="priority-select"
            :value="stats.priority"
            @change="$emit('update-mode', { background: stats.backgroundMode, priority: ($event.target as HTMLSelectElement).value as 'low' | 'normal' | 'high' })"
          >
            <option value="low">低优先级</option>
            <option value="normal">标准优先级</option>
            <option value="high">高优先级</option>
          </select>
        </div>
      </div>
      <p v-if="stats.initialScan" class="init-hint">首次全盘索引中，文件量较大时构建会偏慢，建议先保持后台模式。</p>
    </div>

    <div class="card">
      <div class="progress-row">
        <div>
          <h3>实时进度</h3>
          <p>当前进度 {{ stats.progress }}%</p>
        </div>
        <div class="progress-value">{{ stats.progress }}%</div>
      </div>
      <div class="progress-bar">
        <div class="progress-bar-inner" :style="{ width: `${stats.progress}%` }"></div>
      </div>
      <p class="event-text">当前目录: {{ stats.lastEvent || '暂无事件' }}</p>
    </div>

    <div class="card">
      <table class="result-table">
        <thead>
          <tr>
            <th>根路径</th>
            <th>平台</th>
            <th>文件数</th>
            <th>最近更新</th>
            <th>状态</th>
            <th>监听</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="root in stats.roots" :key="root.rootPath">
            <td>{{ root.rootPath }}</td>
            <td>{{ root.platform }}</td>
            <td>{{ root.fileCount.toLocaleString() }}</td>
            <td>{{ root.lastUpdated }}</td>
            <td>{{ root.status }}</td>
            <td>{{ root.watcherState }}</td>
            <td>
              <button class="table-action" @click="$emit('rebuild-root', root.rootPath)">重建</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<style scoped>
.page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.page-toolbar {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: center;
}

.page-toolbar h2 {
  margin: 0;
}

.page-toolbar p {
  margin: 6px 0 0;
  color: #8fa0b4;
}

.toolbar-actions {
  display: flex;
  gap: 12px;
}

.summary-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 16px;
}

.summary-card,
.card {
  background: #121b26;
  border: 1px solid #243142;
  border-radius: 16px;
  padding: 18px;
}

.summary-card span {
  display: block;
  color: #8fa0b4;
  font-size: 13px;
  margin-bottom: 8px;
}

.summary-card strong {
  font-size: 22px;
}

.progress-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.progress-row h3 {
  margin: 0;
}

.mode-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.mode-row h3 {
  margin: 0;
}

.mode-row p,
.init-hint,
.progress-row p,
.event-text {
  color: #8fa0b4;
}

.mode-actions {
  display: flex;
  align-items: center;
  gap: 12px;
}

.priority-select {
  height: 38px;
  border: 1px solid #304055;
  border-radius: 10px;
  background: #17202d;
  color: #d7e0ea;
  padding: 0 12px;
}

.progress-value {
  font-size: 24px;
  font-weight: 700;
}

.progress-bar {
  height: 12px;
  margin-top: 14px;
  border-radius: 999px;
  background: #0d1520;
  overflow: hidden;
}

.progress-bar-inner {
  height: 100%;
  border-radius: 999px;
  background: linear-gradient(135deg, #2563eb, #0ea5e9);
}

.result-table {
  width: 100%;
  border-collapse: collapse;
}

.result-table th,
.result-table td {
  padding: 14px 12px;
  border-bottom: 1px solid #1f2a39;
  text-align: left;
}

.primary-button,
.danger-button,
.ghost-button,
.table-action {
  height: 38px;
  padding: 0 14px;
  border-radius: 10px;
  cursor: pointer;
}

.primary-button {
  border: none;
  background: linear-gradient(135deg, #2563eb, #0ea5e9);
  color: white;
}

.danger-button {
  border: 1px solid #7f1d1d;
  background: #3b1116;
  color: #fecaca;
}

.ghost-button,
.table-action {
  border: 1px solid #304055;
  background: #17202d;
  color: #d7e0ea;
}
</style>
