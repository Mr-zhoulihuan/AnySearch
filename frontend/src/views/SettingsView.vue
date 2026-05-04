<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import type { Settings } from '../types'

const props = defineProps<{
  settings: Settings
}>()

const emit = defineEmits<{
  (event: 'save', value: Settings): void
}>()

const form = reactive<Settings>({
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

const excludePathsText = ref('')

watch(
  () => props.settings,
  (value) => {
    Object.assign(form, value)
    excludePathsText.value = value.excludePaths.join('\n')
  },
  { immediate: true, deep: true }
)

function submit() {
  const excludePaths = excludePathsText.value
    .split('\n')
    .map((item) => item.trim())
    .filter(Boolean)

  emit('save', {
    ...form,
    indexRoots: [...form.indexRoots],
    excludePaths,
  })
}
</script>

<template>
  <section class="page">
    <div class="page-header">
      <h2>设置</h2>
      <p>调整基础行为、索引参数和搜索体验。</p>
    </div>

    <div class="settings-grid">
      <div class="card">
        <h3>常规</h3>
        <label class="field">
          <span>主题</span>
          <select v-model="form.theme">
            <option value="system">跟随系统</option>
            <option value="dark">深色</option>
            <option value="light">浅色</option>
          </select>
        </label>
        <label class="field">
          <span>语言</span>
          <input v-model="form.language" />
        </label>
        <label class="checkbox-field"><input v-model="form.runInBackground" type="checkbox" /> 后台运行</label>
        <label class="checkbox-field"><input v-model="form.launchAtStartup" type="checkbox" /> 开机启动</label>
      </div>

      <div class="card">
        <h3>索引</h3>
        <label class="checkbox-field"><input v-model="form.indexInBackground" type="checkbox" /> 后台索引</label>
        <label class="checkbox-field"><input v-model="form.enableRealtime" type="checkbox" /> 启用实时监听</label>
        <label class="checkbox-field"><input v-model="form.preferUSNOnWindows" type="checkbox" /> Windows 优先使用 USN</label>
        <label class="field">
          <span>索引优先级</span>
          <select v-model="form.indexPriority">
            <option value="low">低</option>
            <option value="normal">标准</option>
            <option value="high">高</option>
          </select>
        </label>
        <label class="field">
          <span>结果数量上限</span>
          <input v-model.number="form.resultLimit" type="number" min="10" />
        </label>
        <label class="field">
          <span>输入去抖动(ms)</span>
          <input v-model.number="form.debounceMs" type="number" min="50" />
        </label>
      </div>
    </div>

    <div class="card">
      <h3>索引根目录</h3>
      <ul class="path-list">
        <li v-for="path in form.indexRoots" :key="path">{{ path }}</li>
      </ul>
    </div>

    <div class="card">
      <h3>排除路径</h3>
      <p class="helper-text">每行一个路径。保存后会重新构建索引，系统临时目录和常见大目录会自动加入默认排除。</p>
      <textarea v-model="excludePathsText" class="path-editor" rows="8" spellcheck="false"></textarea>
    </div>

    <div class="footer-actions">
      <button class="primary-button" @click="submit">保存设置</button>
    </div>
  </section>
</template>

<style scoped>
.page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.page-header h2 {
  margin: 0;
}

.page-header p {
  margin: 6px 0 0;
  color: #8fa0b4;
}

.settings-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 18px;
}

.card {
  background: #121b26;
  border: 1px solid #243142;
  border-radius: 16px;
  padding: 18px;
}

.card h3 {
  margin-top: 0;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 14px;
}

.field span,
.checkbox-field {
  color: #9cb0c6;
}

input,
select {
  height: 42px;
  border: 1px solid #2d3a4c;
  border-radius: 12px;
  background: #101923;
  color: #e6edf5;
  padding: 0 14px;
  box-sizing: border-box;
}

.checkbox-field {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 12px;
}

.path-list {
  margin: 0;
  padding-left: 18px;
  color: #d7e0ea;
}

.helper-text {
  margin: 0 0 12px;
  color: #8fa0b4;
}

.path-editor {
  width: 100%;
  min-height: 180px;
  padding: 12px 14px;
  border: 1px solid #2d3a4c;
  border-radius: 12px;
  background: #101923;
  color: #e6edf5;
  box-sizing: border-box;
  resize: vertical;
  font: inherit;
}

.footer-actions {
  display: flex;
  justify-content: flex-end;
}

.primary-button {
  height: 40px;
  padding: 0 16px;
  border: none;
  border-radius: 10px;
  background: linear-gradient(135deg, #2563eb, #0ea5e9);
  color: white;
  cursor: pointer;
}
</style>
