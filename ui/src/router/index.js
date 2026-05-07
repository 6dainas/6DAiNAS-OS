import Vue       from 'vue'
import VueRouter from 'vue-router'
import api       from '@/service/api'
import store     from '@/store'
import AuthManager from '@/utils/authManager'
import route     from './route.js'

Vue.use(VueRouter)

const router = new VueRouter({
	mode: 'hash',
	base: process.env.BASE_URL,
	routes: route,
})

// Suppress duplicate-navigation NavigationDuplicated errors (harmless in Vue Router 3).
const originalPush = VueRouter.prototype.push
VueRouter.prototype.push = function push(location) {
	return originalPush.call(this, location).catch((err) => err)
}
const originalReplace = VueRouter.prototype.replace
VueRouter.prototype.replace = function replace(location) {
	return originalReplace.call(this, location).catch((err) => err)
}

// ── First-time setup check ─────────────────────────────────────────────────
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

// ── Role helper ───────────────────────────────────────────────────────────────
const getRole = () => {
	const r = store.state.role
	if (r) return r.toUpperCase()
	try {
		const u = JSON.parse(localStorage.getItem('user') || '{}')
		return (u.role || '').toUpperCase()
	} catch (_) { return '' }
}

const ADMIN_ONLY           = ['/create-user', '/settings', '/apps']
const USER_BLOCKED         = ['/apps', '/settings']
const ONBOARDING_WHITELIST = ['/login', '/logout', '/welcome']

// ── Navigation guard ──────────────────────────────────────────────────────────
router.beforeEach(async (to, from, next) => {

	// ── /logout — user-initiated logout only ─────────────────────────────────
	// Auth failures redirect to /login directly (not /logout) to prevent
	// the recursive loop: logout → api call → 401 → interceptor → logout.
	//
	// Guard with _isLoggingOut to prevent re-entry if the route is somehow
	// triggered twice (e.g. concurrent navigation calls).
	if (to.path === '/logout') {
		console.log('[Router] /logout: clearing session state')
		if (!AuthManager._isLoggingOut) {
			AuthManager.onExpired('user-initiated logout')  // → expired state (dedup guard)

			// Clear local state first — user is logged out immediately
			store.commit('SET_AUTHENTICATED', false)
			store.commit('SET_AUTH_CHECKED', true)
			store.commit('SET_ROLE', '')
			store.commit('SET_ONBOARDING_COMPLETED', false)
			localStorage.removeItem('user')
			localStorage.removeItem('onboardingCompleted')
			localStorage.removeItem('wallpaper')
			localStorage.removeItem('version')

			// Fire-and-forget server cookie expiry via native fetch.
			// Using fetch (not the axios instance) prevents the axios response
			// interceptor from intercepting this POST and triggering a refresh →
			// recursive logout loop.
			fetch('/v1/users/logout', {
				method: 'POST',
				credentials: 'include',
				headers: { 'Content-Type': 'application/json' },
			}).catch(() => {}).finally(() => {
				AuthManager.reset()  // → booting, ready for next login cycle
			})
		}
		console.log('[Router] /logout → /login')
		next('/login')
		return
	}

	// ── Already at /login — avoid redirect loop ────────────────────────────
	// If the interceptor has already navigated here, just render the page.
	if (to.path === '/login' && from.path === '/login') {
		next()
		return
	}

	// ── First-time setup check ─────────────────────────────────────────────
	const needInitRes = await needInit()

	if (to.path === '/welcome') {
		if (needInitRes) { next() } else { next('/login') }
		return
	}

	if (needInitRes) {
		next('/welcome')
		return
	}

	// ── Auth gate ──────────────────────────────────────────────────────────
	// main.js awaits checkAuth before mounting, so authChecked is always true
	// when this guard fires for the initial navigation.  The fallback dispatch
	// is a safety net for programmatic navigations triggered before boot.
	if (!store.state.authChecked) {
		console.log('[Router] authChecked=false — waiting for checkAuth (safety fallback)')
		await store.dispatch('checkAuth')
	}

	const isAuthenticated = store.state.authenticated
	const requireAuth     = to.matched.some(record => record.meta.requireAuth)

	console.log(`[Router] ${to.path} requireAuth=${requireAuth} authenticated=${isAuthenticated}`)

	if (requireAuth && !isAuthenticated) {
		console.log('[Router] unauthenticated → /login')
		next('/login')
		return
	}

	if (to.path === '/login' && isAuthenticated) {
		console.log('[Router] already authenticated → /')
		next('/')
		return
	}

	// ── Onboarding block ──────────────────────────────────────────────────
	// Only block non-root routes; / (dashboard) is allowed while onboarding
	// so the OnboardingModal can render over it.
	if (isAuthenticated && requireAuth && !ONBOARDING_WHITELIST.includes(to.path)) {
		if (!store.state.onboardingCompleted && to.path !== '/') {
			console.log('[Router] onboarding incomplete — blocking navigation to', to.path)
			next(false)
			return
		}
	}

	// ── Role-based route guard ────────────────────────────────────────────
	if (isAuthenticated && requireAuth) {
		const role = getRole()
		if (role === 'VIEWER' && to.path !== '/') {
			console.log('[Router] VIEWER role — redirecting to /')
			next('/')
			return
		}
		if (role === 'USER' && USER_BLOCKED.includes(to.path)) {
			console.log('[Router] USER role — blocked from', to.path)
			next('/')
			return
		}
		if (ADMIN_ONLY.includes(to.path) && role !== 'ADMIN') {
			console.log('[Router] ADMIN-only route — redirecting to /')
			next('/')
			return
		}
	}

	next()
})

export default router
