import { watch } from 'vue'
import { locale, localizePage, switchLocale } from './i18n'

localizePage()
const toggle = document.querySelector<HTMLButtonElement>('#language-switch')
toggle?.addEventListener('click', switchLocale)

const documents = document.querySelectorAll<HTMLElement>('[data-document]')
watch(locale, lang => {
  for (const document of documents) document.hidden = document.dataset.document !== lang
  if (toggle) toggle.lang = lang === 'ru' ? 'en' : 'ru'
}, { immediate: true })
