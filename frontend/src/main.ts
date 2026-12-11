import { localizePage } from './pageLanguage'
import { locale } from './i18n'
import { createApp } from 'vue'
import App from './App.vue'

localizePage(lang => { locale.value = lang })
createApp(App).mount('#app')
