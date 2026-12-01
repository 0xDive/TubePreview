import { computed, onMounted, onUnmounted, ref } from 'vue'
import { api, terminal } from './api'
import type { Config, Mode, Scan } from './api'

function message(error: unknown): string {
  return error instanceof Error ? error.message : 'Неизвестная ошибка'
}

// This composable owns the page's network lifecycle. The backend owns scan state.
export function useScanner() {
  const config = ref<Config | null>(null)
  const current = ref<Scan | null>(null)
  const history = ref<Scan[]>([])
  const error = ref('')
  const notice = ref('')
  const submitting = ref(false)
  const active = computed(() => current.value !== null && !terminal(current.value.state))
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

  async function refreshHistory() {
    try { history.value = await api.history() } catch (e) { error.value = message(e) }
  }

  function apply(scan: Scan) {
    current.value = scan
    if (terminal(scan.state)) {
      disconnect()
      void refreshHistory()
    }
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
        const next = await api.get(id)
        if (token !== generation) return
        apply(next)
        notice.value = ''
      } catch (e) {
        if (token !== generation) return
        notice.value = `Связь потеряна: ${{message(e)}. Повторяем подключение.`
      }
      if (token === generation) timer = setTimeout(() => { void poll() }, 1500)
    }
    source = api.events(id)
    source.onmessage = event => {
      if (token !== generation) return
      try {
        apply(JSON.parse(event.data) as Scan)
        notice.value = ''
      } catch {
        notice.value = 'Не удалось прочитать событие; проверяем состояние через REST.'
        source?.close()
        source = null
        void poll()
      }
    }
    source.onerror = () => {
      if (token !== generation) return
      source?.close()
      source = null
      notice.value = 'SSE недоступен; используем периодическую проверку.'
      void poll()
    }
  }

  async function start(input: string, mode: Mode, locales: string[]) {
    if (submitting.value || active.value) return
    submitting.value = true
    error.value = ''
    notice.value = ''
    try { follow(await api.start(input, mode, locales)) }
    catch (e) { error.value = message(e); await refreshHistory() }
    finally { submitting.value = false }
  }

  async function cancel() {
    if (!current.value || !active.value) return
    try { await api.cancel(current.value.id) } catch (e) { error.value = message(e) }
  }

  async function open(id: string) {
    try { follow(await api.get(id)) } catch (e) { error.value = message(e) }
  }

  onMounted(async () => {
    try {
      config.value = await api.config()
      await refreshHistory()
      const running = history.value.find(item => !terminal(item.state))
      if (running) follow(running)
    } catch (e) { error.value = message(e) }
  })
  onUnmounted(disconnect)
  return { config, current, history, error, notice, active, submitting, start, cancel, open }
}
