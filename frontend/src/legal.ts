import { watch } from 'vue'
import { locale, localizePage } from './i18n'

localizePage()

const documents = document.querySelectorAll<HTMLElement>('[data-document]')
watch(locale, lang => {
  for (const document of documents) document.hidden = document.dataset.document !== lang
}, { immediate: true })
