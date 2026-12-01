<script setup lang="ts">
import { computed } from 'vue'
import { api } from '../api'
import type { Group } from '../gallery'

const props = defineProps<{ group: Group; selected: boolean }>()
const emit = defineEmits<{ select: [sha: string]; copy: [value: string] }>()
const locales = computed(() => [...new Set(props.group.observations.map(p => p.observedLocale).filter(Boolean))])
const variants = computed(() => [...new Set(props.group.observations.map(p => p.variant).filter(Boolean))])
const extensions: Record<string, string> = { 'image/jpeg': 'jpg', 'image/png': 'png', 'image/webp': 'webp' }
const ext = computed(() => extensions[props.group.asset.mime] ?? 'img')
</script>

<template>
  <article class="thumbnail-card" :class="{ selected }">
    <button class="image-button" type="button" :aria-pressed="selected" @click="emit('select', group.asset.sha256)">
      <img :src="api.asset(group.asset.sha256)" :alt="'Обложка ' + group.asset.width + ' × ' + group.asset.height" loading="lazy" />
      <span class="resolution">{{ group.asset.width }} × {{ group.asset.height }}</span>
    </button>
    <div class="thumbnail-body">
      <div class="chips">
        <span v-if="!locales.length && !variants.length" class="chip">{{ group.observations[0]?.kind ?? 'image' }}</span>
        <span v-for="locale in locales" :key="locale" class="chip">{{ locale }}</span>
        <span v-for="variant in variants" :key="variant" class="chip variant">custom_{{ variant }}</span>
      </div>
      <p class="muted small">{{ (group.asset.bytes / 1024).toFixed(0) }} KB · {{ group.asset.mime }} · {{ group.observations.length }} наблюд.</p>
      <div class="card-actions">
        <a class="button secondary" :href="api.asset(group.asset.sha256)" :download="group.asset.sha256 + '.' + ext">Скачать</a>
        <button class="button ghost" type="button" @click="emit('copy', group.observations[0]?.url ?? '')">Копировать URL</button>
      </div>
      <details>
        <summary>Источники и форматы</summary>
        <div v-for="(probe, index) in group.observations" :key="index" class="source-row">
          <span>{{ probe.provider }} · {{ probe.requestedLocale || 'default' }} · {{ probe.asset?.mime }}</span>
          <button class="button ghost" @click="emit('copy', probe.url)">URL</button>
          <a v-if="probe.asset" :href="api.asset(probe.asset.sha256)" :download="probe.asset.sha256">↓</a>
          <span v-if="probe.note" class="warning-text">{{ probe.note }}</span>
        </div>
      </details>
    </div>
  </article>
</template>
