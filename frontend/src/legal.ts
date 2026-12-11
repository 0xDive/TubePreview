import { localizePage } from './pageLanguage'

const documents = document.querySelectorAll<HTMLElement>('[data-document]')
localizePage(lang => {
  for (const document of documents) document.hidden = document.dataset.document !== lang
})
