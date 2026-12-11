import { watch } from 'vue'
import { bindInputAction } from './inputAction'
import { api, RequestError } from './api'
import { localizePage, locale, t } from './i18n'

localizePage()

const lookup = document.querySelector<HTMLFormElement>('#lookup')!
const input = document.querySelector<HTMLInputElement>('#video-link')!
const all = lookup.querySelector<HTMLInputElement>('[name="all"]')!
const submit = lookup.querySelector<HTMLButtonElement>('button[type="submit"]')!
const [findLabel, checkingLabel] = submit.querySelectorAll('span')
const error = document.querySelector<HTMLParagraphElement>('#lookup-error')!
let errorKey: Parameters<typeof t>[0] | undefined

function showError(key?: Parameters<typeof t>[0]) {
  errorKey = key
  error.textContent = key ? t(key) : ''
  error.hidden = !key
  if (key === 'Введите ссылку на YouTube или ID видео из 11 символов.') input.setAttribute('aria-invalid', 'true')
  else input.removeAttribute('aria-invalid')
}

function restoreDraft() {
  const draft = history.state?.lookup
  if (draft) {
    input.value = draft.input
    all.checked = draft.all
  }
}

restoreDraft()
const refreshAction = bindInputAction(input, () => showError('Не удалось прочитать буфер обмена. Вставьте ссылку вручную.'))
window.addEventListener('pageshow', refreshAction)
watch(locale, () => showError(errorKey))
input.addEventListener('input', () => showError())
lookup.addEventListener('submit', async event => {
  event.preventDefault()
  const value = input.value.trim()
  if (submit.disabled) return

  showError()
  submit.disabled = true
  findLabel.hidden = true
  checkingLabel.hidden = false
  let validated = false
  try {
    await api.validateVideo(value, AbortSignal.timeout(8000))
    validated = true
  } catch (reason) {
    if (input.value.trim() === value) {
      showError(reason instanceof RequestError && reason.status === 400
        ? 'Введите ссылку на YouTube или ID видео из 11 символов.'
        : 'Не удалось проверить ссылку. Попробуйте ещё раз.')
      input.focus()
    }
  } finally {
    submit.disabled = false
    findLabel.hidden = false
    checkingLabel.hidden = true
  }

  if (!validated || input.value.trim() !== value) return
  try {
    history.replaceState({ ...history.state, lookup: { input: value, all: all.checked } }, '')
    sessionStorage.setItem('tube:submitted', value)
  } catch {
    // The studio can still open with the video field filled in.
  }
  lookup.submit()
})
