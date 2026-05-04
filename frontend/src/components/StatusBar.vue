<script setup lang="ts">
defineProps<{
  total: number
  indexedFiles: number
  elapsedMs: number
  status: string
  watcherStatus: string
}>()
</script>

<template>
  <footer class="status-bar">
    <span>找到 {{ total }} 项</span>
    <span>已索引 {{ indexedFiles.toLocaleString() }} 项</span>
    <span>{{ elapsedMs }} ms</span>
    <span>{{ status }}</span>
    <span>{{ watcherStatus }}</span>
  </footer>
</template>

<style scoped>
.status-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 18px;
  padding: 12px 24px;
  border-top: 1px solid #253041;
  background: #10161f;
  color: #96a4b5;
  font-size: 13px;
}
</style>
