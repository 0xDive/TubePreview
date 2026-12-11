<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { bindInputAction } from './inputAction'
import { useScanner } from './useScanner'
import { t, locale, languageName } from './i18n'
import CoverViewer from './components/CoverViewer.vue'
import ThumbnailCard from './components/ThumbnailCard.vue'

const query = new URLSearchParams(location.search)
const input = ref(query.get('v')?.trim() || '')
const videoField = ref<HTMLInputElement>()
const pasteDenied = ref(false)
onMounted(() => {
  const refreshAction = bindInputAction(videoField.value!, () => { pasteDenied.value = true })
  watch(locale, refreshAction, { immediate: true })
})
watch(input, () => { pasteDenied.value = false })
const allLanguages = ref(query.get('all') === '1')
const { ready, current, error, notice, active, submitting, start, cancel } = useScanner(!input.value)
const copyStatus = ref<'' | 'Теги скопированы.' | 'Не удалось скопировать теги. Выделите текст тегов и скопируйте вручную.'>('')
const covers = computed(() => current.value?.covers ?? [])
const tags = computed(() => current.value?.tags ?? [])
const titles = computed(() => current.value?.titles ?? [])
const title = computed(() => titles.value.find(row => row.locales.includes(locale.value))?.text || titles.value[0]?.text || (active.value ? t('Ищем превью и теги…') : current.value?.videoId))
const viewer = ref<InstanceType<typeof CoverViewer>>()
const stateText = computed(() => {
  if (current.value?.state === 'failed') return t('Поиск не удался.')
  if (current.value?.state === 'canceled') return t('Поиск остановлен.')
  return ''
})
const tagsMessage = computed(() => {
  if (active.value) return t('Получаем теги…')
  if (current.value?.tagsKnown) {
    return t('В доступных данных YouTube для этого видео тегов нет.')
  }
  return t('Теги получить не удалось.')
})

watch(ready, loaded => {
  if (!loaded || !input.value) return
  let submitted: string | null = null
  try {
    submitted = sessionStorage.getItem('tube:submitted')
    sessionStorage.removeItem('tube:submitted')
  } catch {
    // The prefilled form remains usable.
  }
  if (submitted === input.value) search()
})

function search() {
  const value = input.value.trim()
  if (!value) return
  copyStatus.value = ''
  void start(value, allLanguages.value)
}

async function copyTags() {
  try {
    await navigator.clipboard.writeText(tags.value.join(', '))
    copyStatus.value = 'Теги скопированы.'
  } catch {
    copyStatus.value = 'Не удалось скопировать теги. Выделите текст тегов и скопируйте вручную.'
  }
}
</script>

<template>
  <main id="main" class="wrap" :class="current ? 'workspace' : 'home-search'">
    <h1 v-if="!current">{{ t('Превью и теги YouTube') }}</h1>
    <form class="search-bar" @submit.prevent="search">
      <div class="search-fields">
        <svg class="icon link-icon" aria-hidden="true"><use href="/assets/icons.svg#link"/></svg>
        <label class="sr-only" for="video">{{ t('Ссылка на YouTube или ID видео') }}</label>
        <input id="video" ref="videoField" v-model="input" :placeholder="t('Ссылка на видео или ID')" required autocomplete="off" spellcheck="false" maxlength="2048" inputmode="url">
        <button type="button" class="edit-input" hidden>
          <svg class="icon" aria-hidden="true"><use href="/assets/icons.svg#clipboard"/></svg>
        </button>
        <button class="primary" :disabled="!ready || active || submitting">
          {{ submitting ? t('Запускаем…') : t('Найти') }}
          <svg class="icon" aria-hidden="true"><use href="/assets/icons.svg#arrow-right-bold"/></svg>
        </button>
      </div>
      <label class="language-option"><input type="checkbox" v-model="allLanguages" :disabled="active || submitting" aria-describedby="expanded-hint"> {{ t('Все превью') }}</label>
      <p class="search-hint" id="expanded-hint">{{ t('Поиск по языкам и вариантам может занять около минуты.') }}</p>
    </form>
    <p v-if="pasteDenied" class="message error" role="alert">{{ t('Не удалось прочитать буфер обмена. Вставьте ссылку вручную.') }}</p>
    <p v-else-if="error" class="message error" role="alert">{{ error }}</p>
    <p v-else-if="notice" class="message" role="status">{{ notice }}</p>

    <div v-if="current" class="report">
      <h1 aria-live="polite">{{ current.state === 'queued' ? t('Поиск в очереди. Начнём автоматически.') : title }}</h1>
      <div v-if="active" class="progress-row">
        <progress :value="current.progress ?? 0" max="100" :aria-label="t('Ход поиска')"></progress>
        <span>{{ current.progress ?? 0 }}%</span>
        <button class="text-button" @click="cancel">{{ t('Остановить') }}</button>
      </div>
      <p v-else-if="stateText" class="message" role="status">{{ stateText }}</p>

      <section class="report-section" aria-labelledby="covers-title">
        <h2 id="covers-title">{{ t('Превью') }} <span v-if="covers.length" class="section-count">{{ covers.length }}</span></h2>
        <div v-if="covers.length" class="gallery">
          <ThumbnailCard v-for="(cover, index) in covers" :key="cover.asset.pixelSha256" :group="cover" :eager="index === 0" @open="viewer?.open(index)" />
        </div>
        <p v-else class="message" role="status">{{ active ? t('Ищем превью…') : t('Превью не найдены.') }}</p>
      </section>

      <CoverViewer ref="viewer" :covers="covers" />
      <section v-if="titles.length > 1" class="report-section">
        <h2>{{ t('Названия') }}</h2>
        <ul class="title-list" role="list">
          <li v-for="row in titles" :key="row.text">
            <span>{{ row.text }}</span>
            <details v-if="row.locales.length > 3">
              <summary>{{ t('Языки') }} ({{ row.locales.length }})</summary>
              {{ row.locales.map(languageName).join(', ') }}
            </details>
            <small v-else-if="row.locales.length">{{ row.locales.map(languageName).join(', ') }}</small>
          </li>
        </ul>
      </section>
      <section class="report-section" aria-labelledby="tags-title">
        <div class="section-head">
          <h2 id="tags-title">{{ t('Теги') }} <span v-if="tags.length" class="section-count">{{ tags.length }}</span></h2>
          <button v-if="tags.length" class="outline" @click="copyTags">
            <svg class="icon" aria-hidden="true"><use href="/assets/icons.svg#copy"/></svg>
            {{ t('Копировать все') }}
          </button>
        </div>
        <ul v-if="tags.length" class="tags" role="list">
          <li v-for="tag in tags" :key="tag">{{ tag }}</li>
        </ul>
        <p v-else class="message" role="status">{{ tagsMessage }}</p>
        <p v-if="copyStatus" class="message" role="status">{{ t(copyStatus) }}</p>
      </section>
    </div>
  </main>
</template>
