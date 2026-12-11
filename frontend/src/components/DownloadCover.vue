<script setup lang="ts">
import { ref } from 'vue'
import { api } from '../api'
import type { Asset } from '../generated'
import { t } from '../i18n'

const props = defineProps<{ asset: Asset; image?: HTMLImageElement; caption?: string }>()
const busy = ref(false)
const failedAsset = ref<string>()

async function encodePng(image: HTMLImageElement): Promise<Blob> {
  await image.decode()
  const canvas = document.createElement('canvas')
  canvas.width = image.naturalWidth
  canvas.height = image.naturalHeight
  try {
    const context = canvas.getContext('2d')
    if (!context) throw new Error('Canvas unavailable')
    context.drawImage(image, 0, 0)
    return await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob(blob => blob ? resolve(blob) : reject(new Error('PNG encoding failed')), 'image/png')
    })
  } finally {
    canvas.width = 0
  }
}

async function download() {
  if (busy.value) return
  const { asset, image } = props
  busy.value = true
  failedAsset.value = undefined
  try {
    const link = document.createElement('a')
    link.download = asset.sha256 + '.png'
    if (asset.mime === 'image/png') {
      link.href = api.asset(asset.sha256)
    } else {
      if (!image) throw new Error('Missing thumbnail')
      const url = URL.createObjectURL(await encodePng(image))
      link.href = url
      // Allow the browser to start the download before releasing the blob.
      setTimeout(() => URL.revokeObjectURL(url), 1000)
    }
    link.click()
  } catch {
    failedAsset.value = asset.sha256
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <button type="button" :class="{ outline: caption }" :aria-disabled="busy" :aria-busy="busy"
    :aria-label="caption ? t('Скачать PNG') + ' · ' + caption : t('Скачать PNG')" :title="t('Скачать PNG')" @click="download">
    <svg class="icon" aria-hidden="true"><use href="/assets/icons.svg#download-simple"/></svg>
    <template v-if="caption">{{ t('Скачать') }}</template>
  </button>
  <span v-if="failedAsset === asset.sha256" class="download-error" role="alert">{{ t('Не удалось создать PNG. Попробуйте ещё раз.') }}</span>
</template>
