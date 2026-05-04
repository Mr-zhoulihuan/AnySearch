<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, toRefs } from 'vue'
import type { SearchFilters } from '../types'
import { Quit, WindowIsMaximised, WindowMinimise, WindowToggleMaximise } from '../../wailsjs/runtime/runtime'

const showFilters = ref(false)
const isMaximised = ref(false)

const props = defineProps<{
  currentView: 'search' | 'index' | 'settings'
  filters: SearchFilters
}>()
const { currentView, filters } = toRefs(props)

const emit = defineEmits<{
  (event: 'change-view', value: 'search' | 'index' | 'settings'): void
  (event: 'update-filters', value: SearchFilters): void
}>()

function updateType(value: string) {
  emit('update-filters', { ...props.filters, type: value as SearchFilters['type'] })
}

function updateExt(value: string) {
  emit('update-filters', { ...props.filters, ext: value })
}

function updateSort(value: string) {
  emit('update-filters', { ...props.filters, sort: value as SearchFilters['sort'] })
}

async function syncWindowState() {
  try {
    isMaximised.value = await WindowIsMaximised()
  } catch {
    isMaximised.value = false
  }
}

function handleWindowResize() {
  void syncWindowState()
}

onMounted(() => {
  void syncWindowState()
  window.addEventListener('resize', handleWindowResize)
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', handleWindowResize)
})
</script>

<template>
  <header class="app-header">
    <div class="brand">
      <div class="brand-mark">go</div>
      <div>
        <div class="brand-title">AnySearch</div>
      </div>
    </div>

    <nav class="nav">
      <button :class="['nav-item', { active: currentView === 'search' }]" @click="$emit('change-view', 'search')">搜索</button>
      <button :class="['nav-item', { active: currentView === 'index' }]" @click="$emit('change-view', 'index')">索引管理</button>
      <button :class="['nav-item', { active: currentView === 'settings' }]" @click="$emit('change-view', 'settings')">设置</button>
    </nav>

    <div class="header-right">
      <div class="actions">
      <div v-if="currentView === 'search'" class="filter-dropdown">
        <button class="ghost-button" @click="showFilters = !showFilters">筛选器</button>
        <div v-if="showFilters" class="filter-panel">
          <label class="field">
            <span>类型</span>
            <select :value="filters.type" @change="updateType(($event.target as HTMLSelectElement).value)">
              <option value="all">全部</option>
              <option value="file">文件</option>
              <option value="dir">文件夹</option>
            </select>
          </label>
          <label class="field">
            <span>扩展名</span>
            <input
              :value="filters.ext"
              placeholder="例如 md、go、vue"
              @input="updateExt(($event.target as HTMLInputElement).value)"
            />
          </label>
          <label class="field">
            <span>排序</span>
            <select :value="filters.sort" @change="updateSort(($event.target as HTMLSelectElement).value)">
              <option value="score">相关度</option>
              <option value="name">名称</option>
              <option value="modTime">修改时间</option>
              <option value="size">大小</option>
            </select>
          </label>
        </div>
      </div>
      </div>

      <div class="window-controls">
        <button class="window-button" title="最小化" @click="WindowMinimise()">_</button>
        <button class="window-button" :title="isMaximised ? '还原' : '最大化'" @click="WindowToggleMaximise()">
          {{ isMaximised ? '[]' : '[ ]' }}
        </button>
        <button class="window-button close-button" title="关闭" @click="Quit()">X</button>
      </div>
    </div>
  </header>
</template>

<style scoped>
.app-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  padding: 18px 24px;
  border-bottom: 1px solid #253041;
  background: rgba(17, 22, 30, 0.92);
  -webkit-app-region: drag;
  --wails-draggable: drag;
}

.brand {
  display: flex;
  align-items: center;
  gap: 14px;
}

.brand-mark {
  display: grid;
  place-items: center;
  width: 42px;
  height: 42px;
  border-radius: 12px;
  background: linear-gradient(135deg, #38bdf8, #0ea5e9);
  color: #041018;
  font-weight: 800;
}

.brand-title {
  font-size: 18px;
  font-weight: 700;
}

.brand-subtitle {
  font-size: 12px;
  color: #93a4b8;
}

.nav {
  display: flex;
  gap: 10px;
}

.header-right,
.actions {
  display: flex;
  align-items: center;
  gap: 12px;
}

.nav-item,
.ghost-button,
.window-button {
  height: 38px;
  padding: 0 14px;
  border: 1px solid #304055;
  border-radius: 10px;
  background: #17202d;
  color: #d7e0ea;
  cursor: pointer;
  -webkit-app-region: no-drag;
  --wails-draggable: no-drag;
}

.nav-item.active {
  background: #244d73;
  border-color: #3b82f6;
  color: #eff6ff;
}

.filter-dropdown {
  position: relative;
  -webkit-app-region: no-drag;
  --wails-draggable: no-drag;
}

.filter-panel {
  position: absolute;
  top: calc(100% + 10px);
  right: 0;
  width: 260px;
  padding: 14px;
  border: 1px solid #304055;
  border-radius: 14px;
  background: #111a24;
  box-shadow: 0 18px 40px rgba(0, 0, 0, 0.35);
  z-index: 10;
  -webkit-app-region: no-drag;
  --wails-draggable: no-drag;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 12px;
  color: #9cb0c6;
  font-size: 13px;
}

.field:last-child {
  margin-bottom: 0;
}

.field input,
.field select {
  height: 38px;
  border: 1px solid #304055;
  border-radius: 10px;
  background: #17202d;
  color: #d7e0ea;
  padding: 0 12px;
  -webkit-app-region: no-drag;
  --wails-draggable: no-drag;
}

.nav {
  -webkit-app-region: no-drag;
  --wails-draggable: no-drag;
}

.window-controls {
  display: flex;
  gap: 8px;
  -webkit-app-region: no-drag;
  --wails-draggable: no-drag;
}

.window-button {
  min-width: 42px;
  padding: 0;
}

.close-button:hover {
  background: #8b1e2d;
  border-color: #ef4444;
}
</style>
