/*
 * @LastEditors: zhanghengxin ezreal.zhang@icewhale.org
 * @LastEditTime: 2022/12/1 下午8:21
 * @FilePath: /CasaOS-UI/src/router/index.js
 * @Description:
 *
 * Copyright (c) 2022 by IceWhale, All Rights Reserved.
 */

import Vue       from 'vue'
import VueRouter from 'vue-router'
import api       from '@/service/api'
import store     from '@/store'
import route     from './route.js'

Vue.use(VueRouter)

const routes = route

const router = new VueRouter({
	mode: 'hash',
	base: process.env.BASE_URL,
	routes
})

const originalPush = VueRouter.prototype.push
VueRouter.prototype.push = function push(location) {
	return originalPush.call(this, location).catch((err) => err)
}

const needInit = async () => {
	if (store.state.needInitialization) {
		return true
	}
	try {
		let userStatusRes = await api.users.getUserStatus();
		// data.success is the app-level code (0 = SUCCESS), not the HTTP status.
		// Axios only reaches here on 2xx, so just check the initialized flag.
		if (userStatusRes.data.data && !userStatusRes.data.data.initialized) {
			store.commit('SET_NEED_INITIALIZATION', true)
			store.commit('SET_INIT_KEY', userStatusRes.data.data.key)
			localStorage.removeItem("access_token");
			localStorage.removeItem("refresh_token");
			return true
		} else {
			return false
		}
	} catch (error) {
		console.error(error)
		return false
	}
}


// Returns the current user's role from store or localStorage fallback.
const getRole = () => {
	const r = store.state.role
	if (r) return r.toUpperCase()
	try {
		const u = JSON.parse(localStorage.getItem('user') || '{}')
		return (u.role || '').toUpperCase()
	} catch (_) { return '' }
}

// VIEWER-blocked paths, USER-blocked paths
const ADMIN_ONLY = ['/create-user', '/settings', '/apps']
const USER_BLOCKED = ['/apps', '/settings']

router.beforeEach(async (to, from, next) => {
	const accessToken = localStorage.getItem("access_token");
	const version = localStorage.getItem("version");
	const requireAuth = to.matched.some(record => record.meta.requireAuth);

	let needInitRes = await needInit();

	if (to.path !== '/welcome') {
		if (needInitRes) {
			next('/welcome');
			return
		}

		if (requireAuth && !accessToken) {
			next('/login');
			return
		}

		switch (to.path) {
			case "/login":
				if (accessToken) { next('/'); return }
				break;
			case "/logout":
				localStorage.removeItem("access_token");
				localStorage.removeItem("refresh_token");
				localStorage.removeItem("wallpaper");
				localStorage.removeItem("user");
				store.commit('SET_ROLE', '')
				store.commit('SET_ONBOARDING_COMPLETED', false)
				next('/login');
				return;
		}

		// Role-based route guard (only when authenticated)
		if (accessToken && requireAuth) {
			const role = getRole()
			if (role === 'VIEWER' && to.path !== '/') {
				next('/'); return
			}
			if (role === 'USER' && USER_BLOCKED.includes(to.path)) {
				next('/'); return
			}
			if (ADMIN_ONLY.includes(to.path) && role !== 'ADMIN') {
				next('/'); return
			}
		}

		if (version == null && requireAuth) {
			localStorage.removeItem("access_token");
			next('/login');
			return
		}

		next();
	} else {
		if (needInitRes) {
			next();
		} else {
			next("/login");
		}
	}
});


export default router
