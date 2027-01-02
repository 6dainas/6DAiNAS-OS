import 'intersection-observer'
import Vue from 'vue'
import App from '@/App.vue'
import CloseButton from '@/components/CloseButton.vue'
import router from '@/router'
import store from '@/store'
import i18n, { setLocale } from '@/plugins/i18n'
import api from '@/service/api.js'
import openAPI from '@/service/index.js'
import Buefy from 'buefy'
import VueFullscreen from 'vue-fullscreen'
import Vue2TouchEvents from 'vue2-touch-events'
import VueSocialSharing from 'vue-social-sharing'
import VueSocketIOExt from 'vue-socket.io-extended';
import messageBus from '@/events/index.js'
import VueDOMPurifyHTML from 'vue-dompurify-html'
import SafeMessages from '@/plugins/safe-messages'


// Import Styles
// Swiper's CSS uses native CSS nesting, which Sass rejects, so it is imported
// here rather than from app.scss (where Swiper 5's CSS used to be).
import 'swiper/css'
import 'swiper/css/navigation'
import 'swiper/css/pagination'
import '@/assets/css/markdown-body.css'
import '@/assets/scss/app.scss'
import VAnimateCss from 'v-animate-css';

const io = require("socket.io-client");

const isDev = process.env.NODE_ENV === 'dev';
const protocol = document.location.protocol
const wsProtocol = protocol === 'https:' ? 'wss:' : 'ws:'
const devIp = process.env.VUE_APP_DEV_IP
const devPort = process.env.VUE_APP_DEV_PORT
const localhost = document.location.host
const localhostName = document.location.hostname
const baseIp = isDev ? `${devIp}` : `${localhostName}`
const baseURL = isDev ? `${devIp}:${devPort}` : `${localhost}`

// The message bus authenticates websockets and socket.io with the HttpOnly
// session cookie that login and token refresh set (browsers can't send an
// Authorization header there, and tokens no longer go in URLs). A UI that
// was signed in before the cookie existed asks for one first.
const socket = io( {
	transports: ['websocket', 'polling'],
	path: '/v2/message_bus/socket.io/',
	autoConnect: false,
});
const connectSocket = () => socket.connect();
if (localStorage.getItem("access_token")) {
	api.users.createBrowserSession().catch(() => {}).finally(connectSocket);
} else {
	connectSocket();
}

Vue.use(Buefy)
// Toast, snackbar, notification, dialog and modal messages render as text
// unless marked with trustedHtml() (Buefy itself renders them with v-html).
Vue.use(SafeMessages)
Vue.use(VueFullscreen)
Vue.use(VAnimateCss, { animateCSSPath: '/css/animate.min.css' });
Vue.use(Vue2TouchEvents)
Vue.use(VueSocketIOExt, socket);
Vue.use(VueSocialSharing);
Vue.use(VueDOMPurifyHTML, {
	default: {
		ALLOWED_ATTR: ['target', 'href']
	}
});

Vue.component('CloseButton', CloseButton)

Vue.config.productionTip = false
Vue.prototype.$api = api;
Vue.prototype.$openAPI = openAPI;
Vue.prototype.$baseIp = baseIp;
Vue.prototype.$baseURL = baseURL;
Vue.prototype.$protocol = protocol;
Vue.prototype.$wsProtocol = wsProtocol;


// Create an EventBus
Vue.prototype.$EventBus = new Vue();
Vue.prototype.$messageBus = messageBus;

// The saved language is loaded first, so the page doesn't flash in English.
setLocale(i18n.locale).then(() => {
	new Vue({
		router,
		i18n,
		store,
		render: h => h(App)
	}).$mount('#app')
})





