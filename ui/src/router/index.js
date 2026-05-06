import Vue       from 'vue'
import VueRouter from 'vue-router'
import api       from '@/service/api'
import store     from '@/store'
import route     from './route.js'

Vue.use(VueRouter)

const router = new VueRouter({
	mode: 'hash',
	base: process.env.BASE_URL,
	routes: route,
})

// Suppress duplicate-navigation errors (harmless in Vue Router 3).
const originalPush = VueRouter.prototype.push
VueRouter.prototype.push = function push(location) {
	return originalPush.call(this, location).catch((err) => err)
}

// ── Initialization check ──────────────────────────────────────────────────────
const needInit = async () => {
	if (store.state.needInitialization) return true
	try {
		const userStatusRes = await api.users.getUserStatus()
		if (userStatusRes.data.data && !userStatusRes.data.data.initialized) {
			store.commit('SET_NEED_INITIALIZATION', true)
			store.commit('SET_INIT_KEY', userStatusRes.data.data.key)
			return true
		}
		return false
	} catch {
		return false
	}
}

// ── Auth check — deduped promise so page load only hits the API once ──────────
let _authCheckPromise = null
const ensureAuthChecked = () => {
	if (store.state.authenticated !== null) return Promise.resolve()
	if (!_authCheckPromise) {
		_authCheckPromise = store.dispatch('checkAuth').finally(() => {
			_authCheckPromise = null
		})
	}
	return _authCheckPromise
}

// ── Role helper ───────────────────────────────────────────────────────────────
const getRole = () => {
	const r = store.state.role
	if (r) return r.toUpperCase()
	try {
		const u = JSON.parse(localStorage.getItem('user') || '{}')
		return (u.role || '').toUpperCase()
	} catch (_) { return '' }
}

const ADMIN_ONLY      = ['/create-user', '/settings', '/apps']
const USER_BLOCKED    = ['/apps', '/settings']
const ONBOARDING_WHITELIST = ['/login', '/logout', '/welcome']

// ── Navigation guard ──────────────────────────────────────────────────────────
router.beforeEach(async (to, from, next) => {

	// ── Logout route: clear local state, invalidate server cookies, redirect ──
	if (to.path === '/logout') {
		try { await api.users.logout() } catch (_) {}
		localStorage.removeItem('user')
		localStorage.removeItem('wallpaper')
		localStorage.removeItem('version')
		localStorage.removeItem('onboardingCompleted')
		store.commit('SET_AUTHENTICATED', false)
		store.commit('SET_ROLE', '')
		store.commit('SET_ONBOARDING_COMPLETED', false)
		next('/login')
		return
	}

	// ── First-time setup check ─────────────────────────────────────────────────
	const needInitRes = await needInit()

	if (to.path !== '/welcome') {
		if (needInitRes) { next('/welcome'); return }

		// ── Validate auth state via httpOnly cookie ────────────────────────────
		await ensureAuthChecked()
		const isAuthenticated = store.state.authenticated
		const requireAuth = to.matched.some(record => record.meta.requireAuth)

		if (requireAuth && !isAuthenticated) {
			next('/login')
			return
		}

		if (to.path === '/login' && isAuthenticated) {
			next('/')
			return
		}

		// ── Onboarding block ──────────────────────────────────────────────────
		if (isAuthenticated && requireAuth && !ONBOARDING_WHITELIST.includes(to.path)) {
			if (!store.state.onboardingCompleted && to.path !== '/') {
				next(false)
				return
			}
		}

		// ── Role-based route guard ────────────────────────────────────────────
		if (isAuthenticated && requireAuth) {
			const role = getRole()
			if (role === 'VIEWER' && to.path !== '/') { next('/'); return }
			if (role === 'USER' && USER_BLOCKED.includes(to.path)) { next('/'); return }
			if (ADMIN_ONLY.includes(to.path) && role !== 'ADMIN') { next('/'); return }
		}

		next()
	} else {
		if (needInitRes) { next() } else { next('/login') }
	}
})

export default router
