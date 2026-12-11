<script setup lang="ts">
import { computed, ref } from 'vue'
import { coverCaption, t } from '../i18n'
import DownloadCover from './DownloadCover.vue'
import { api } from '../api'
import type { Group } from '../gallery'

const props = defineProps<{ group: Group; eager?: boolean }>()
defineEmits<{open: []}>()
const caption = computed(() => coverCaption(props.group))
const image = ref<HTMLImageElement>()
</script>

<template>
  <article class="cover">
    <button class="cover-image enlarge" :aria-label="t('Увеличить') + ' · ' + caption" @click="$emit('open')">
      <img ref="image" :src="api.asset(group.asset.sha256)" :alt="caption" :loading="eager ? 'eager' : 'lazy'" decoding="async">
      <svg class="icon expand-icon" aria-hidden="true"><use href="/assets/icons.svg#arrows-out-simple"/></svg>
    </button>
    <div class="cover-body">
      <div class="cover-name"><h3>{{ caption }}</h3><span>{{ group.asset.width }} × {{ group.asset.height }}</span></div>
      <DownloadCover :asset="group.asset" :image="image" :caption="caption" />
    </div>
  </article>
</template>
