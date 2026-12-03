import { t } from './i18n'
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { api, RequestError, terminal } from './api'
import type { Scan } from './api'

function message(error: unknown): string {
  return error instanceof Error ? error.message : t('Неизвестная ошибка')
}

// This composable owns the page's network lifecycle. The backend owns scan state.
export function useScanner(resumeExisting = true) {
  const current = shallowRef<Scan | null>(null)
  const error = ref('')
  const notice = ref('')
  const submitting = ref(false)
  const active = computed(() => current.value !== null && !terminal(current.value.state))
  const lifetime = new AbortController()
  const { signal } = lifetime
  let source: EventSource | null = null
  let timer: ReturnType<typeof setTimeout> | null = null
  let generation = 0

  function disconnect() {
    generation++
    source?.close()
    source = null
    if (timer !== null) clearTimeout(timer)
    timer = null
  }

  function apply(scan: Scan) {
    current.value = scan
    if (terminal(scan.state)) disconnect()
  }

  function follow(scan: Scan) {
    disconnect()
    apply(scan)
    if (terminal(scan.state)) return
    const token = generation
    const id = scan.id
    async function poll() {
      if (token !== generation) return
      try {
        const next = await api.get(id, signal)
        if (token !== generation) return
        apply(next)
        notice.value = ''
      } catch (e) {
        if (token !== generation) return
        if (e instanceof RequestError && e.status === 404) {
          disconnect()
          current.value = null
          notice.value = t('Поиск больше недоступен. Запустите его снова.')
          return
        }
        notice.value = t('Связь потеряна. Повторяем подключение.')
      }
      if (token === generation) timer = setTimeout(() => { void poll() }, 1500)
    }
    const stream = api.events(id)
    source = stream
    function fallback() {
      if (source !== stream) return
      stream.close()
      source = null
      notice.value = t('Восстанавливаем связь с поиском…')
      void poll()
    }
    stream.onmessage = event => {
      if (source !== stream) return
      try {
        apply(JSON.parse(event.data) as Scan)
        notice.value = ''
      } catch {
        fallback()
      }
    }
    stream.onerror = fallback
  }

  async function start(input: string, allLanguages: boolean) {
    if (signal.aborted || !ready.value || submitting.value || active.value) return
    submitting.value = true
    current.value = null
    error.value = ''
    notice.value = ''
    try {
      const config = allLanguages ? await api.config(signal) : undefined
      if (signal.aborted) return
      if (config && !config.experimental) {
        throw new Error(t('Расширенный поиск превью отключён на сервере.'))
      }
      const scan = await api.start(input, config?.locales, signal)
      if (!signal.aborted) follow(scan)
    } catch (e) {
      if (signal.aborted) return
      if (e instanceof RequestError && e.status === 409) {
        notice.value = t('Очередь поиска заполнена. Попробуйте ещё раз через минуту.')
      } else {
        error.value = message(e)
      }
    } finally { submitting.value = false }
  }

  async function cancel() {
    if (!current.value || !active.value) return
    try { await api.cancel(current.value.id, signal) } catch (e) { if (!signal.aborted) error.value = message(e) }
  }

  const ready = ref(false)
  onMounted(async () => {
    try {
      if (!resumeExisting) return
      const running = (await api.history(signal)).find(item => !terminal(item.state))
      if (running && !signal.aborted) {
        const scan = await api.get(running.id, signal)
        if (!signal.aborted) follow(scan)
      }
    } catch (e) {
      if (!signal.aborted) error.value = message(e)
    } finally {
      if (!signal.aborted) ready.value = true
    }
  })
  onUnmounted(() => {
    lifetime.abort()
    disconnect()
  })
  return { ready, current, error, notice, active, submitting, start, cancel }
}
