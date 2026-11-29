<template>
  <div v-if="html" class="markdown-body" v-html="html"></div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import DOMPurify from 'dompurify'
import { marked } from 'marked'
import '@/styles/announcement-markdown.css'

const props = withDefaults(defineProps<{
  content?: string | null
}>(), {
  content: '',
})

marked.setOptions({
  breaks: true,
  gfm: true,
})

const html = computed(() => {
  const raw = props.content?.trim()
  if (!raw) return ''
  const parsed = marked.parse(raw) as string
  return DOMPurify.sanitize(parsed, { USE_PROFILES: { html: true } })
})
</script>
