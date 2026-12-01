<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api } from './api'
import type { Mode, Probe } from './api'
import { groupImages } from './gallery'
import { useScanner } from './useScanner'
import ThumbnailCard from './components/ThumbnailCard.vue'

const { config, current, history, error, notice, active, submitting, start, cancel, open } = useScanner()
const input = ref('')
const mode = ref<Mode>('deep')
const localeInput = ref('')
const tab = ref<'images' | 'metadata' | 'diagnostics' | 'history'>('images')
const filter = ref('all')
const outcomeFilter = ref('all')
const selection = ref<string[]>([])
const feedback = ref('')
const groups = computed(() => groupImages(current.value?.probes ?? []))
const visibleGroups = computed(() => filter.value === 'all' ? groups.value : groups.value.filter(g =>
  g.observations.some(p => filter.value === 'localized' ? p.kind === 'localized' : filter.value === 'variants' ? Boolean(p.variant) : p.kind === filter.value)))
const selected = computed(() => groups.value.filter(g => selection.value.includes(g.asset.sha256)))
const tags = computed(() => [...new Set(current.value?.metadata.flatMap(m => m.tags ?? []) ?? [])])
const locales = computed(() => new Set(current.value?.probes.filter(p => p.asset && p.observedLocale).map(p => p.observedLocale)).size)
const variants = computed(() => new Set(current.value?.probes.filter(p => p.asset && p.variant).map(p => p.variant)).size)
const probes = computed(() => (current.value?.probes ?? []).filter(p => outcomeFilter.value === 'all' || p.outcome === outcomeFilter.value))
const statuses: Record<string, string> = { queued: 'В очереди', running: 'Сканирование', completed: 'Завершено', partial: 'Частично', failed: 'Не удалось', canceled: 'Отменено' }
const tabs = [{ id: 'images', label: 'Обложки' }, { id: 'metadata', label: 'Метаданные' }, { id: 'diagnostics', label: 'Диагностика' }, { id: 'history', label: 'История' }] as const

watch(() => current.value?.id, () => { selection.value = []; filter.value = 'all'; outcomeFilter.value = 'all' })
function submit() {
  tab.value = 'images'
  void start(input.value, mode.value, localeInput.value.split(/[,;\s]+/).filter(Boolean))
}
function toggle(sha: string) {
  selection.value = selection.value.includes(sha) ? selection.value.filter(s => s !== sha) : [...selection.value.slice(-1), sha]
}
async function copy(value: string) {
  try { await navigator.clipboard.writeText(value); feedback.value = 'Скопировано' }
  catch { feedback.value = 'Копирование недоступно — используйте HTTPS.' }
}
function exportReport() {
  if (!current.value) return
  const blob = new Blob([JSON.stringify(current.value, null, 2)], { type: 'application/json' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url; a.download = `tubepreview-${current.value.videoId}.json`; a.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
function describe(p: Probe) {
  return [p.requestedLocale, p.requestedRegion, p.observedLocale && `→ ${p.observedLocale}`].filter(Boolean).join(' · ') || 'default'
}
function selectHistory(id: string) { tab.value = 'images'; void open(id) }
</script>

<template>
  <header class="topbar">
    <div class="brand"><span class="brand-mark" aria-hidden="true">▶</span><strong>TubePreview<span class="brand-dot">.</span></strong><span class="byline">by GoDive</span></div>
    <a class="button ghost" href="/api/docs">API</a>
    <div class="top-status"><span class="status-dot" :class="{ online: config !== null }"></span>{{ config ? 'Self-hosted' : 'Подключение' }}</div>
  </header>

  <main class="shell">
    <section class="hero">
      <div class="eyebrow">YOUTUBE / VIDEO INSPECTOR</div>
      <h1>Один ролик.<br /><span>Больше обложек.</span></h1>
      <p>Найдите доступные обложки, языковые версии, альтернативные варианты, заголовки и теги.</p>
      <form class="scan-form" @submit.prevent="submit">
        <label for="video">Ссылка на видео или Video ID</label>
        <div class="input-row">
          <input id="video" v-model="input" placeholder="https://www.youtube.com/watch?v=…" autocomplete="off" required maxlength="2048" />
          <button class="button primary" :disabled="active || submitting || !config">{{ submitting ? 'Запуск…' : 'Анализировать' }} <span aria-hidden="true">→</span></button>
        </div>
        <div class="options">
          <fieldset><legend>Режим</legend>
            <label class="radio"><input v-model="mode" type="radio" value="quick" /> Быстрый</label>
            <label class="radio"><input v-model="mode" type="radio" value="deep" /> Глубокий</label>
          </fieldset>
          <label class="locale-option">Локали (необязательно)<input v-model="localeInput" placeholder="en-US, ja, es, ru" :disabled="!config?.experimental" /></label>
        </div>
        <p v-if="config && !config.experimental" class="muted small">Экспериментальные источники выключены на сервере. Доступны стандартные обложки{{ config.hasAPIKey ? ' и Data API' : '' }}.</p>
        <p v-if="config?.experimental" class="muted small">Экспериментальные источники включены. Непроверенные варианты и ограничения будут указаны в отчёте.</p>
      </form>
    </section>

    <p v-if="error" class="alert error" role="alert">{{ error }}</p>
    <p v-if="notice" class="alert" role="status">{{ notice }}</p>
    <p v-if="feedback" class="feedback" role="status">{{ feedback }} <button class="button ghost" @click="feedback = ''">×</button></p>

    <section v-if="current" class="summary">
      <div class="summary-head">
        <div><div class="eyebrow">{{ current.videoId }}</div><h2>{{ current.metadata.find(m => m.title)?.title || 'Результаты сканирования' }}</h2></div>
        <div class="summary-actions"><span class="chip">{{ statuses[current.state] }}</span><button v-if="active" class="button secondary" @click="cancel">Отменить</button><button class="button secondary" @click="exportReport">JSON ↓</button></div>
      </div>
      <div class="metrics">
        <div><strong>{{ groups.length }}</strong><span>Группы изображений</span></div>
        <div><strong>{{ locales }}</strong><span>Обнаруженные локали</span></div>
        <div><strong>{{ variants }}</strong><span>Маркеры вариантов</span></div>
        <div><strong>{{ tags.length }}</strong><span>Уникальные теги</span></div>
      </div>
      <div class="progress-label"><span>Проверено {{ current.attempted }} / {{ current.planned || '…' }} кандидатов</span><span>Бюджет {{ current.budget }}</span></div>
      <progress v-if="current.planned" :value="current.attempted" :max="current.planned" aria-label="Прогресс сканирования"></progress>
      <div v-if="current.warnings.length" class="warnings"><p v-for="warning in current.warnings" :key="warning">{{ warning }}</p></div>
    </section>

    <nav class="tabs" aria-label="Результаты">
      <button v-for="item in tabs" :key="item.id" :class="{ active: tab === item.id }" :aria-pressed="tab === item.id" @click="tab = item.id">{{ item.label }}</button>
    </nav>

    <section v-if="tab === 'images'">
      <div v-if="current" class="section-head">
        <div><h2>Галерея</h2><p class="muted small">Группировка по идентичным декодированным пикселям. Выберите до двух карточек для сравнения.</p></div>
        <select v-model="filter" aria-label="Фильтр обложек"><option value="all">Все изображения</option><option value="default">Основные</option><option value="localized">Локализованные</option><option value="variants">Альтернативы</option><option value="generated_frame">Кадры</option></select>
      </div>
      <div v-if="selected.length" class="compare">
        <div class="section-head"><h3>Сравнение ({{ selected.length }}/2)</h3><button class="button ghost" @click="selection = []">Сбросить</button></div>
        <div class="compare-grid"><img v-for="group in selected" :key="group.asset.sha256" :src="api.asset(group.asset.sha256)" alt="Выбранное изображение" /></div>
      </div>
      <div v-if="visibleGroups.length" class="gallery">
        <ThumbnailCard v-for="group in visibleGroups" :key="group.asset.pixelSha256" :group="group" :selected="selection.includes(group.asset.sha256)" @select="toggle" @copy="copy" />
      </div>
      <div v-else class="empty"><strong>{{ active ? 'Идёт поиск изображений…' : current ? 'Нет изображений для этого фильтра' : 'Готов к анализу' }}</strong><p>Результаты появятся здесь по мере обработки.</p></div>
    </section>

    <section v-else-if="tab === 'metadata'">
      <div v-if="tags.length" class="panel">
        <div class="section-head"><h2>Теги из источников</h2><button class="button secondary" @click="copy(tags.join(', '))">Копировать все</button></div>
        <div class="chips"><button v-for="tag in tags" :key="tag" class="chip" @click="copy(tag)">{{ tag }}</button></div>
        <p class="muted small">Объединение наблюдаемых наборов; исходные наборы ниже.</p>
      </div>
      <article v-for="(meta, index) in current?.metadata ?? []" :key="index" class="panel metadata">
        <div class="eyebrow">{{ meta.provider }} · {{ meta.requestedLocale || 'default' }}</div>
        <h3>{{ meta.title || 'Без заголовка' }}</h3>
        <p v-if="meta.channelTitle" class="muted">{{ meta.channelTitle }} · {{ meta.publishedAt }}</p>
        <details v-if="meta.description"><summary>Описание</summary><p class="description">{{ meta.description }}</p><button class="button secondary" @click="copy(meta.description || '')">Копировать</button></details>
        <p v-if="meta.tags === null" class="muted small">Теги не возвращены источником.</p>
        <div v-else class="chips"><span v-for="tag in meta.tags" :key="tag" class="chip">{{ tag }}</span><span v-if="!meta.tags.length" class="muted small">Пустой набор тегов.</span></div>
        <details v-if="meta.translations && Object.keys(meta.translations).length"><summary>Опубликованные переводы ({{ Object.keys(meta.translations).length }})</summary><div v-for="(translation, language) in meta.translations" :key="language" class="translation"><strong>{{ language }}</strong><p>{{ translation.title }}</p><p class="description muted">{{ translation.description }}</p></div></details>
      </article>
      <div v-if="!current?.metadata.length" class="empty">Метаданные пока не получены.</div>
    </section>

    <section v-else-if="tab === 'diagnostics'">
      <div class="section-head"><h2>Журнал проверок</h2><select v-model="outcomeFilter" aria-label="Статус проверки"><option value="all">Все статусы</option><option value="ok">Успешные</option><option value="not_found">Не найдено</option><option value="blocked">Ограничено</option><option value="skipped_cooldown">Пропущено</option><option value="invalid_image">Некорректное изображение</option><option value="unavailable">Недоступно</option><option value="error">Ошибки</option></select></div>
      <div v-if="probes.length" class="table-wrap">
        <table><thead><tr><th>Источник</th><th>URL / контекст</th><th>Результат</th><th>Время</th></tr></thead><tbody>
          <tr v-for="(probe, index) in probes" :key="index"><td>{{ probe.provider }}</td><td class="url-cell"><code>{{ probe.url }}</code><small>{{ describe(probe) }}</small><button class="button ghost" @click="copy(probe.url)">Копировать</button></td><td><span :class="['result', probe.outcome]">{{ probe.httpStatus || '—' }} · {{ probe.outcome }}</span><small v-if="probe.note">{{ probe.note }}</small></td><td>{{ probe.elapsedMs }} ms</td></tr>
        </tbody></table>
      </div>
      <div v-else class="empty">Нет проверок для этого фильтра.</div>
    </section>

    <section v-else>
      <h2>Последние сканирования</h2>
      <div v-if="!history.length" class="empty">История пуста.</div>
      <button v-for="item in history" :key="item.id" class="history-row" @click="selectHistory(item.id)"><div><strong>{{ item.metadata.find(m => m.title)?.title || item.videoId }}</strong><small>{{ item.videoId }} · {{ new Date(item.createdAt).toLocaleString() }}</small></div><span class="chip">{{ statuses[item.state] }}</span></button>
    </section>

    <footer>TubePreview by GoDive · Наблюдаемые данные, не гарантия всех вариантов и не статистика A/B-теста.</footer>
  </main>
</template>
