import assert from 'node:assert/strict'
import { afterEach, mock, spyOn, test } from 'bun:test'
import { setImmediate as flush } from 'node:timers/promises'
import { createRenderer } from 'vue'
import { useScanner } from '../src/useScanner.ts'
import { api } from '../src/api.ts'

afterEach(() => mock.restore())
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

test('a late history response cannot reconnect an unmounted page', async () => {
  const history = Promise.withResolvers()
  spyOn(api, 'history').mockImplementation(() => history.promise)
  const get = spyOn(api, 'get').mockImplementation(async () => running)
  const events = spyOn(api, 'events').mockImplementation(() => ({ close() {} }))
  const page = mountScanner()
  page.unmount()
  history.resolve([running])
  await flush()
  assert.equal(get.mock.calls.length, 0)
  assert.equal(events.mock.calls.length, 0)
})

test('leaving during the locale lookup cannot submit a scan', async () => {
  spyOn(api, 'history').mockImplementation(async () => [])
  const config = Promise.withResolvers()
  spyOn(api, 'config').mockImplementation(() => config.promise)
  const start = spyOn(api, 'start').mockImplementation(async () => running)
  spyOn(api, 'events').mockImplementation(() => ({ close() {} }))
  const page = mountScanner()
  await flush()
  const pending = page.session.start('video', true)
  page.unmount()
  config.resolve({ experimental: true, locales: ['ru'] })
  await pending
  assert.equal(start.mock.calls.length, 0)
})

test('a closed event stream can switch to polling only once', async () => {
  spyOn(api, 'history').mockImplementation(async () => [running])
  const reply = Promise.withResolvers()
  const get = spyOn(api, 'get').mockImplementation(() => reply.promise)
  get.mockImplementationOnce(async () => running)
  const stream = { close() {} }
  spyOn(api, 'events').mockImplementation(() => stream)
  const page = mountScanner()
  await flush()
  const staleError = stream.onerror
  stream.onmessage({ data: 'invalid JSON' })
  staleError()
  assert.equal(get.mock.calls.length, 2) // One history restore and one poll.
  reply.resolve({ ...running, state: 'completed' })
  await flush()
  page.unmount()
  assert.equal(page.session.current.value.state, 'completed')
})
