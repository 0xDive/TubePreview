import { localizePage, switchLocale } from './i18n'
localizePage()
document.querySelector('#language-switch')?.addEventListener('click', switchLocale)
const lookup = document.querySelector<HTMLFormElement>('#lookup')
const input = document.querySelector<HTMLInputElement>('#video-link')

lookup?.addEventListener('submit', () => {
  if (!input) return
  try {
    sessionStorage.setItem('tube:submitted', input.value.trim())
  } catch {
    // The studio can still open with the video field filled in.
  }
})
