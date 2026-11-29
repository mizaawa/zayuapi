<template>
  <div class="markdown-editor" :class="{ 'is-preview': mode === 'preview' }">
    <div class="markdown-editor-toolbar" role="tablist" :aria-label="ariaLabel">
      <button
        type="button"
        role="tab"
        class="markdown-editor-tab"
        :class="{ 'is-active': mode === 'write' }"
        :aria-selected="mode === 'write'"
        @click="mode = 'write'"
      >
        {{ writeLabel }}
      </button>
      <button
        type="button"
        role="tab"
        class="markdown-editor-tab"
        :class="{ 'is-active': mode === 'preview' }"
        :aria-selected="mode === 'preview'"
        @click="mode = 'preview'"
      >
        {{ previewLabel }}
      </button>
      <span class="markdown-editor-hint">{{ hint }}</span>
    </div>

    <textarea
      v-show="mode === 'write'"
      :id="id"
      :value="modelValue"
      :rows="rows"
      class="input markdown-editor-input"
      :placeholder="placeholder"
      :aria-label="ariaLabel"
      @input="handleInput"
    ></textarea>

    <div v-show="mode === 'preview'" class="markdown-editor-preview" :data-testid="previewTestId">
      <MarkdownContent v-if="modelValue.trim()" :content="modelValue" />
      <p v-else class="markdown-editor-empty">{{ emptyPreviewLabel }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import MarkdownContent from './MarkdownContent.vue'

const props = withDefaults(defineProps<{
  modelValue: string
  id?: string
  rows?: number
  maxRunes?: number
  placeholder?: string
  ariaLabel?: string
  hint?: string
  writeLabel?: string
  previewLabel?: string
  emptyPreviewLabel?: string
  previewTestId?: string
}>(), {
  id: undefined,
  rows: 4,
  maxRunes: 0,
  placeholder: '',
  ariaLabel: 'Markdown editor',
  hint: 'Markdown supported',
  writeLabel: 'Write',
  previewLabel: 'Preview',
  emptyPreviewLabel: 'Nothing to preview yet.',
  previewTestId: 'markdown-editor-preview',
})

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const mode = ref<'write' | 'preview'>('write')

function handleInput(event: Event) {
  const target = event.target as HTMLTextAreaElement
  let value = target.value
  if (props.maxRunes > 0) {
    value = Array.from(value).slice(0, props.maxRunes).join('')
    if (target.value !== value) target.value = value
  }
  emit('update:modelValue', value)
}
</script>

<style scoped>
.markdown-editor {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.markdown-editor-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
}

.markdown-editor-tab {
  border-radius: 0.6rem;
  border: 1px solid var(--md-sys-color-outline);
  background: var(--md-sys-color-surface);
  padding: 0.25rem 0.7rem;
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--md-sys-color-on-surface-variant);
  transition: background 150ms ease, color 150ms ease, border-color 150ms ease;
}

.markdown-editor-tab:hover {
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface);
}

.markdown-editor-tab.is-active {
  border-color: var(--md-sys-color-primary);
  background: var(--md-sys-color-primary);
  color: var(--md-sys-color-on-primary);
}

.markdown-editor-hint {
  margin-left: auto;
  font-size: 0.6875rem;
  color: var(--md-sys-color-on-surface-variant);
}

.markdown-editor-input {
  min-height: 6rem;
  resize: vertical;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 0.8125rem;
  line-height: 1.6;
}

.markdown-editor-preview {
  min-height: 6rem;
  border-radius: 0.75rem;
  border: 1px solid var(--md-sys-color-outline);
  background: var(--md-sys-color-surface);
  padding: 0.75rem 1rem;
}

.markdown-editor-empty {
  margin: 0;
  font-size: 0.8125rem;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
