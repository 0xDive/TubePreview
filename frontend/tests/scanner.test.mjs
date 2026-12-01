import assert from 'node:assert/strict'
import { after, test } from 'node:test'
import { setImmediate as flush } from 'node:timers/promises'
import { createRenderer } from 'vue'
import { createServer } from 'vite'

// Use the same TS resolver as the studio and exercise Vue's real mount hooks.
const vite = await createServer({ configFile: false, server: { middlewareMode: true, hmr: false, watch: null } })
after(() => vite.close())
const { useScanner } = await vite.ssrLoadModule('/src/useScanner.ts')
const { api } = await vite.ssrLoadModule('/src/api.ts')
const renderer = createRenderer({
  createComment: () => ({}), insert() {}, remove() {}, parentNode: () => null, nextSibling: () => null,
})
function mountScanner() {
  let session
  const app = renderer.createApp({ setup() { session = useScanner(); return () => null } })
  app.mount({})
  return { session, unmount: () => app.unmount() }
}
const running = { id: 'existing', state: 'running' }

test('a late history response cannot reconnect an unmounted page', async t => {
  const history = Promise.withResolvers()
  t.mock.method(api, 'history', () => history.promise)
  const get = t.mock.method(api, 'get', async () => running)
  const events = t.mock.method(api, 'events', () => ({ close() {} }))
  const page = mountScanner()
  page.unmount()
  history.resolve([running])
  await flush()
  assert.equal(get.mock.callCount(), 0)
  assert.equal(events.mock.callCount(), 0)
})

test('leaving during the locale lookup cannot submit a scan', async t => {
  t.mock.method(api, 'history', async () => [])
  const config = Promise.withResolvers()
  t.mock.method(api, 'config', () => config.promise)
  const start = t.mock.method(api, 'start', async () => running)
  t.mock.method(api, 'events', () => ({ close() {} }))
  const page = mountScanner()
  await flush()
  const pending = page.session.start('video', true)
  page.unmount()
  config.resolve({ experimental: true, locales: ['ru'] })
  await pending
  assert.equal(start.mock.callCount(), 0)
})

test('a closed event stream can switch to polling only once', async t => {
  t.mock.method(api, 'history', async () => [running])
  const reply = Promise.withResolvers()
  const get = t.mock.method(api, 'get', () => reply.promise)
  get.mock.mockImplementationOnce(async () => running)
  const stream = { close() {} }
  t.mock.method(api, 'events', () => stream)
  const page = mountScanner()
  t.after(page.unmount)
  await flush()
  const staleError = stream.onerror
  stream.onmessage({ data: 'invalid JSON' })
  staleError()
  assert.equal(get.mock.callCount(), 2) // One history restore and one poll.
  reply.resolve({ ...running, state: 'completed' })
  await flush()
  assert.equal(page.session.current.value.state, 'completed')
})
