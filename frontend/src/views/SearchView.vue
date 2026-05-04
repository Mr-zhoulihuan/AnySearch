<script setup lang="ts">
import type { FileEntry, SearchResponse } from '../types'

defineProps<{
  query: string
  loading: boolean
  response: SearchResponse
}>()

defineEmits<{
  (event: 'update:query', value: string): void
  (event: 'search'): void
}>()

function formatSize(size: number) {
  if (size < 1024) return `${size} B`
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`
  return `${(size / (1024 * 1024)).toFixed(1)} MB`
}

function formatTime(value: number) {
  return new Date(value * 1000 || value).toLocaleString()
}

function itemType(item: FileEntry) {
  return item.isDir ? '文件夹' : (item.ext || '文件')
}

function formatElapsed(ms: number) {
  if (ms < 1000) {
    return `${ms} ms`
  }
  return `${(ms / 1000).toFixed(2)} s`
}
</script>

<template>
  <section class="search-view">
    <div class="search-box">
      <input
        :value="query"
        class="search-input"
        placeholder="搜索文件、文件夹、路径..."
        @input="$emit('update:query', ($event.target as HTMLInputElement).value)"
        @keydown.enter="$emit('search')"
      />
    </div>

    <div v-if="response.status === 'Building'" class="search-hint">
      正在建立全盘索引，首次构建时搜索和结果刷新会偏慢。
    </div>

    <div class="result-panel">
      <div class="panel panel-title">
        <h3>搜索结果</h3>
        <div class="result-meta">
          <span v-if="loading">查询中...</span>
          <span v-else>{{ response.total }} 项，耗时 {{ formatElapsed(response.elapsedMs) }}</span>
        </div>
      </div>

      <div class="table-wrap">
        <table class="result-table">
          <thead>
            <tr>
              <th>名称</th>
              <th>路径</th>
              <th>类型</th>
              <th>修改时间</th>
              <th>大小</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in response.items" :key="item.id">
              <td>{{ item.name }}</td>
              <td class="path-cell">{{ item.path }}</td>
              <td>{{ itemType(item) }}</td>
              <td>{{ formatTime(item.modTime) }}</td>
              <td>{{ formatSize(item.size) }}</td>
            </tr>
            <tr v-if="!response.items.length">
              <td colspan="5" class="empty-cell">暂无结果</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>
</template>

<style scoped>
.search-view {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.search-box {
  display: flex;
  gap: 12px;
}

.search-hint {
  padding: 10px 14px;
  border: 1px solid #2d3a4c;
  border-radius: 12px;
  background: #111a24;
  color: #9cb0c6;
  font-size: 13px;
}

.search-input,
select,
input {
  width: 100%;
  height: 44px;
  border: 1px solid #2d3a4c;
  border-radius: 12px;
  background: #101923;
  color: #e6edf5;
  padding: 0 14px;
  box-sizing: border-box;
}

.panel {
  background: #121b26;
  border: 1px solid #243142;
  border-radius: 16px;
  padding: 18px;
}

.panel h3 {
  margin: 0 0 14px;
}

.panel-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.result-panel {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.table-wrap {
  overflow: auto;
  border: 1px solid #243142;
  border-radius: 16px;
  background: #101923;
}

.result-table {
  width: 100%;
  border-collapse: collapse;
}

.result-table th,
.result-table td {
  padding: 14px 16px;
  border-bottom: 1px solid #1f2a39;
  text-align: left;
  font-size: 14px;
}

.result-table th {
  position: sticky;
  top: 0;
  background: #131d28;
  color: #9ab0c7;
}

.path-cell,
.empty-cell {
  color: #8fa0b4;
}

.empty-cell {
  text-align: center;
}
</style>
