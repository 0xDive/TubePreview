import { watch } from 'vue'
import { locale, t } from './i18n'

export function bindInputAction(input: HTMLInputElement, onDenied: () => void) {
  const edit = input.form!.querySelector<HTMLButtonElement>('.edit-input')!
  const editIcon = edit.querySelector('use')!
  function updateEditButton() {
    edit.hidden = !input.value && !navigator.clipboard?.readText
    edit.title = input.value ? t('Очистить поле') : t('Вставить из буфера обмена')
    edit.setAttribute('aria-label', edit.title)
    editIcon.setAttribute('href', input.value ? '/assets/icons.svg#x' : '/assets/icons.svg#clipboard')
  }

  edit.addEventListener('click', async () => {
    input.focus()
    if (input.value) {
      input.value = ''
    } else {
      try {
        const text = await navigator.clipboard.readText()
        if (input.value) return
        input.value = text.trim().slice(0, input.maxLength)
      } catch {
        if (!input.value) onDenied()
        return
      }
    }
    input.dispatchEvent(new Event('input', { bubbles: true }))
  })

  input.addEventListener('input', updateEditButton)
  watch(locale, updateEditButton, { immediate: true })
  return updateEditButton
}
