<script setup lang="ts">
import { computed } from 'vue'
import { coverCaption, t } from '../i18n'
import { api } from '../api'
import type { Group } from '../gallery'

const props = defineProps<{ group: Group; eager?: boolean }>()
defineEmits<{open: []}>()
const caption = computed(() => coverCaption(props.group))
const ext = computed(() => props.group.asset.mime.split('/')[1]?.replace('jpeg', 'jpg'))
</script>

<template>
  <article class="cover">
    <button class="cover-image enlarge" :aria-label="t('Увеличить') + ' · ' + caption" @click="$emit('open')">
      <img :src="api.asset(group.asset.sha256)" :alt="caption" :loading="eager ? 'eager' : 'lazy'" decoding="async">
      <svg class="icon expand-icon" aria-hidden="true"><use href="/assets/icons.svg#arrows-out-simple"/></svg>
    </button>
    <div class="cover-body">
      <div class="cover-name"><h3>{{ caption }}</h3><span>{{ group.asset.width }} × {{ group.asset.height }}</span></div>
      <a class="outline" :href="api.asset(group.asset.sha256)" :download="group.asset.sha256 + '.' + ext" :aria-label="t('Скачать') + ' · ' + caption">
        <svg class="icon" aria-hidden="true"><use href="/assets/icons.svg#download-simple"/></svg>
        {{ t('Скачать') }}
      </a>
    </div>
  </article>
</template>
