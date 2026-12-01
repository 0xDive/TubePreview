import { localizePage } from './i18n'
import { createApp } from 'vue'
import App from './App.vue'

localizePage()
createApp(App).mount('#app')
