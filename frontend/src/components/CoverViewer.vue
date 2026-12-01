<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref } from 'vue'
import { api } from '../api'
import { coverCaption, t } from '../i18n'
import type { Group } from '../gallery'

const props = defineProps<{ covers: Group[] }>()
const dialog = ref<HTMLDialogElement>()
const stage = ref<HTMLElement>()
const index = ref(0)
const cover = computed(() => props.covers[index.value])
const fit = ref(1)
const scale = ref(1)
const x = ref(0)
const y = ref(0)
const maxScale = 8
const dragging = ref(false)
type Point = { x: number; y: number }
const pointers = new Map<number, Point>()
let start: Point | undefined
let backgroundTap = false
let swipe = false
let observer: ResizeObserver | undefined

function reset() {
  const box = stage.value
  const asset = cover.value?.asset
  if (!box || !asset) return
  fit.value = Math.min(1, box.clientWidth / asset.width, box.clientHeight / asset.height)
  scale.value = fit.value
  x.value = y.value = 0
}

async function open(i: number) {
  index.value = i
  await nextTick()
  dialog.value?.showModal()
  reset()
  if (stage.value) {
    observer = new ResizeObserver(reset)
    observer.observe(stage.value)
  }
}
function cleanup() {
  observer?.disconnect()
  pointers.clear()
  dragging.value = false
}
onUnmounted(cleanup)

function move(step: number) {
  if (props.covers.length <= 1) return
  index.value = (index.value + step + props.covers.length) % props.covers.length
  reset()
}
function place(dx: number, dy: number) {
  if (!stage.value || !cover.value) return
  const limitX = Math.max(0, (cover.value.asset.width * scale.value - stage.value.clientWidth) / 2)
  const limitY = Math.max(0, (cover.value.asset.height * scale.value - stage.value.clientHeight) / 2)
  x.value = Math.max(-limitX, Math.min(dx, limitX))
  y.value = Math.max(-limitY, Math.min(dy, limitY))
}
function zoom(target: number, anchor?: Point, shift = { x: 0, y: 0 }) {
  const box = stage.value?.getBoundingClientRect()
  if (!box) return
  const next = Math.max(fit.value, Math.min(target, maxScale))
  const ratio = next / scale.value
  const cx = anchor ? anchor.x - box.left - box.width / 2 : 0
  const cy = anchor ? anchor.y - box.top - box.height / 2 : 0
  scale.value = next
  place(cx + (x.value - cx) * ratio + shift.x, cy + (y.value - cy) * ratio + shift.y)
}
function wheel(e: WheelEvent) {
  const unit = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? stage.value!.clientHeight : 1
  zoom(scale.value * Math.exp(-e.deltaY * unit * .002), { x: e.clientX, y: e.clientY })
}
function down(e: PointerEvent) {
  if (e.button !== 0 || pointers.size >= 2) return
  const p = { x: e.clientX, y: e.clientY }
  pointers.set(e.pointerId, p)
  start = p
  backgroundTap = pointers.size === 1 && e.target === stage.value
  swipe = pointers.size === 1 && e.pointerType === 'touch' && scale.value === fit.value
  dragging.value = true
  stage.value?.setPointerCapture(e.pointerId)
}
function drag(e: PointerEvent) {
  const prev = pointers.get(e.pointerId)
  if (!prev) return
  const p = { x: e.clientX, y: e.clientY }
  const other = [...pointers.entries()].find(([id]) => id !== e.pointerId)?.[1]
  if (start && Math.hypot(p.x - start.x, p.y - start.y) > 5) backgroundTap = false
  if (other) {
    const distance = Math.hypot(prev.x - other.x, prev.y - other.y)
    if (distance > 0) zoom(scale.value * Math.hypot(p.x - other.x, p.y - other.y) / distance,
      { x: (prev.x + other.x) / 2, y: (prev.y + other.y) / 2 },
      { x: (p.x - prev.x) / 2, y: (p.y - prev.y) / 2 })
  } else {
    place(x.value + p.x - prev.x, y.value + p.y - prev.y)
  }
  pointers.set(e.pointerId, p)
}
function release(e: PointerEvent) {
  if (!pointers.delete(e.pointerId)) return
  dragging.value = pointers.size > 0
  if (e.type === 'pointerup' && start) {
    const dx = e.clientX - start.x
    const dy = e.clientY - start.y
    if (swipe && Math.abs(dx) > 55 && Math.abs(dx) > Math.abs(dy) * 1.5) move(dx < 0 ? 1 : -1)
    else if (backgroundTap && Math.hypot(dx, dy) < 5) dialog.value?.close()
  }
  swipe = backgroundTap = false
}
function shortcut(e: KeyboardEvent) {
  if (e.ctrlKey || e.metaKey || e.altKey) return
  switch (e.key) {
    case 'ArrowLeft': move(-1); break
    case 'ArrowRight': move(1); break
    case '=': case '+': zoom(scale.value * 1.5); break
    case '-': zoom(scale.value / 1.5); break
    case '0': reset(); break
    case '1': zoom(1); break
    default: return
  }
  e.preventDefault()
}
defineExpose({ open })
</script>
<template>
  <dialog ref="dialog" class="viewer" aria-labelledby="viewer-caption" @keydown="shortcut" @close="cleanup" @click.self="dialog?.close()">
    <template v-if="cover">
      <div ref="stage" class="viewer-stage" :class="{ pannable: scale > fit, dragging }"
        @wheel.prevent="wheel" @pointerdown="down" @pointermove="drag" @pointerup="release"
        @pointercancel="release" @lostpointercapture="release"
        @dblclick.prevent="zoom(scale > fit ? fit : Math.max(1, fit * 2), { x: $event.clientX, y: $event.clientY })">
        <img :src="api.asset(cover.asset.sha256)" :alt="coverCaption(cover)" draggable="false"
          :width="cover.asset.width" :height="cover.asset.height"
          :style="{ transform: 'translate(-50%, -50%) translate(' + x + 'px, ' + y + 'px) scale(' + scale + ')' }">
      </div>
      <div class="viewer-caption" id="viewer-caption">
        <span>{{ coverCaption(cover) }}</span>
        <span v-if="covers.length > 1">{{ index + 1 }} / {{ covers.length }}</span>
      </div>
      <div class="viewer-actions">
        <a :href="api.asset(cover.asset.sha256)" :download="cover.asset.sha256 + '.' + cover.asset.mime.split('/')[1]?.replace('jpeg', 'jpg')" :aria-label="t('Скачать')" :title="t('Скачать')">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4"/></svg>
        </a>
        <button autofocus :aria-label="t('Закрыть')" :title="t('Закрыть')" @click="dialog?.close()">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18"/></svg>
        </button>
      </div>
      <template v-if="covers.length > 1">
        <button class="viewer-prev" :aria-label="t('Предыдущая')" @click="move(-1)"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m15 5-7 7 7 7"/></svg></button>
        <button class="viewer-next" :aria-label="t('Следующая')" @click="move(1)"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m9 5 7 7-7 7"/></svg></button>
      </template>
      <div class="viewer-zoom">
        <button :disabled="scale <= fit" :aria-label="t('Уменьшить')" :title="t('Уменьшить')" @click="zoom(scale / 1.5)">−</button>
        <output>{{ Math.round(scale * 100) }}%</output>
        <button :disabled="scale >= maxScale" :aria-label="t('Увеличить')" :title="t('Увеличить')" @click="zoom(scale * 1.5)">+</button>
        <button :aria-label="t('Вписать')" :title="t('Вписать')" @click="reset"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 4H4v5m11-5h5v5M4 15v5h5m11-5v5h-5"/></svg></button>
      </div>
    </template>
  </dialog>
</template>
