import Vue      from 'vue'
import VueI18n  from 'vue-i18n'
import messages from '@/assets/lang'
import { i18nOptions } from './i18n-options'

Vue.use(VueI18n)

const i18n = new VueI18n({
	...i18nOptions,
	// Define defalut language
	locale: localStorage.getItem('lang') || 'en_us',
	messages
})
export default i18n
