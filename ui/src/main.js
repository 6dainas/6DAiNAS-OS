import 'intersection-observer'
import Vue from 'vue'
import App from '@/App.vue'
import router from '@/router'
import store from '@/store'
import i18n from '@/plugins/i18n'
import api from '@/service/api.js'
import openAPI from '@/service/index.js'
import Buefy from 'buefy'
import VueFullscreen from 'vue-fullscreen'
import Vue2TouchEvents from 'vue2-touch-events'
import VueSocialSharing from 'vue-social-sharing'
import VueSocketIOExt from 'vue-socket.io-extended';
import messageBus from '@/events/index.js'
import VueDOMPurifyHTML from 'vue-dompurify-html'
import AuthManager from '@/utils/authManager'
import { installRuntimeGuards } from '@/utils/runtime'
import '@/plugins/apiSanitizer'
import RuntimeGuardPlugin from '@/core/runtimeGuard'
import { ApiClientPlugin } from '@/runtime/apiClient'
import socketManager from '@/utils/socketManager'
import { createRuntimeClient } from '@/api/runtimeClient'
import axios from 'axios'

// Import Styles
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
const wsURL = `${wsProtocol}//${baseURL}`

// WebSocket — message-bus bypasses JWT for the upgrade handshake, so this
// connects successfully regardless of auth state.  Cookies are sent
// automatically by the browser (same-origin, withCredentials=true).
const socket = io({
	transports: ['websocket', 'polling'],
	path: '/v2/message_bus/socket.io/',
	reconnectionAttempts: 5,
	timeout: 5000,
});
socket.on('connect_error', () => {
	// message-bus unavailable — suppress error flood in console
});

Vue.use(Buefy)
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

Vue.config.productionTip = false

Vue.config.errorHandler = (err, vm, info) => {
	const name = vm?.$options?.name || vm?.$options?._componentTag || 'unknown'
	console.error(`[GLOBAL UI ERROR] in <${name}> (${info}):`, err?.message || err)
	// Unlock any loading state on the faulting component so the UI doesn't freeze
	if (vm?.$data) {
		if ('isLoading' in vm.$data) vm.$data.isLoading = false
		if ('loading'   in vm.$data) vm.$data.loading   = false
		if ('pending'   in vm.$data) vm.$data.pending   = false
	}
	// Expose to devtools: window.__6dainas_debug.lastError
	try {
		window.__6dainas_debug = window.__6dainas_debug || {}
		window.__6dainas_debug.lastError = { component: name, info, message: err?.message, ts: Date.now() }
	} catch (_) {}
}

Vue.config.warnHandler = (msg, vm, trace) => {
	console.warn('[VUE WARN]', msg, trace)
}

Vue.prototype.$api = api;
Vue.prototype.$openAPI = openAPI;
Vue.prototype.$baseIp = baseIp;
Vue.prototype.$baseURL = baseURL;
Vue.prototype.$protocol = protocol;
Vue.prototype.$wsProtocol = wsProtocol;

// Create an EventBus
Vue.prototype.$EventBus = new Vue();
Vue.prototype.$messageBus = messageBus;

// Install global runtime safety guards (Module 6 — Sprint.23)
installRuntimeGuards(Vue)
Vue.use(RuntimeGuardPlugin)
Vue.use(ApiClientPlugin)  // Sprint.33 — $apiClient with per-category timeouts + debug ring

/**
 * BOOT SEQUENCE — Phase 2: Auth-gated mount
 *
 * 1. checkAuth calls GET /v1/users/current using the httpOnly session cookie.
 *    If the access token is expired the axios interceptor transparently tries
 *    one refresh before checkAuth resolves.
 * 2. Regardless of the result, authChecked is set to true (in the finally{} of
 *    the checkAuth action).
 * 3. ONLY THEN is Vue mounted.  When the router fires its first beforeEach guard
 *    it will always see authChecked===true and make a deterministic routing decision
 *    without racing against an in-flight API call.
 *
 * Using .finally() (not await) ensures the app always mounts — even on network
 * failure or unexpected exception — so the user sees a login page rather than
 * a blank screen.
 */
AuthManager.startCheck()  // booting → checking

store.dispatch('checkAuth')
	.then(() => {
		if (store.state.authenticated) {
			AuthManager.onAuthenticated()  // checking → authenticated
		} else {
			// Not authenticated yet — expired or fresh install; router will redirect
			AuthManager.onExpired('checkAuth: unauthenticated on boot')
		}
	})
	.catch(() => {
		AuthManager.onExpired('checkAuth: error')
	})
	.finally(() => {
		AuthManager.bootComplete()  // authenticated → ready (no-op if expired/onboarding)

		new Vue({
			router,
			i18n,
			store,
			render: h => h(App)
		}).$mount('#app')

		// Wire the WebSocket lifecycle manager after Vue is mounted.
		// `socket` is the io() instance created above — it's already injected
		// into Vue via VueSocketIOExt, so passing it directly avoids any
		// prototype-access timing issue.
		//
		// Bug 20 fix: pass runtimeClient so socketManager can invalidate
		// the TTL cache on install/uninstall lifecycle events. Without this,
		// the dashboard app grid can show stale data for up to 60 s after
		// an install completes because stable() responses are cached.
		const _runtimeClientInstance = createRuntimeClient(axios)
		socketManager.init(socket, store, axios, _runtimeClientInstance)
	})





