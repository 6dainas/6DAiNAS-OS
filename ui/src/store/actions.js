import $api from "@/service/api.js";

const actions = {
  /**
   * checkAuth — validate the session by calling GET /v1/users/current.
   *
   * The server authenticates via the httpOnly `6dainas_access_token` cookie.
   * If the access token is expired the axios interceptor in service.js will
   * transparently attempt one refresh before this await resolves.
   *
   * IMPORTANT: this action NEVER calls logout() and NEVER resets onboarding
   * state.  Its only job is to set authenticated + authChecked.  The router
   * guard reads those flags and redirects to /login if needed.  Onboarding
   * state is only updated from the server's response (SET_USER sets it from
   * user.onboarding_completed).
   */
  async checkAuth({ commit }) {
    console.log('[Auth] Boot: hydration start — GET /v1/users/current')
    try {
      const res = await $api.users.getUserInfo()
      if (res?.data?.data) {
        commit('SET_USER', res.data.data)
        commit('SET_AUTHENTICATED', true)
        console.log('[Auth] Boot: hydration success — session valid')
      } else {
        commit('SET_AUTHENTICATED', false)
        console.log('[Auth] Boot: hydration — empty response body, treating as unauthenticated')
      }
    } catch (err) {
      // 401 → interceptor already attempted refresh; if refresh also failed the
      // interceptor set authenticated=false and will redirect to /login after boot.
      // Any network or 5xx error → treat as unauthenticated (don't logout).
      commit('SET_AUTHENTICATED', false)
      const status = err?.response?.status
      console.log('[Auth] Boot: hydration failed', status ? `HTTP ${status}` : '(network error)')
    } finally {
      // Always mark boot check as complete so the router guard can proceed.
      commit('SET_AUTH_CHECKED', true)
    }
  },

	// GET_HARDWARE_INFO(context, val) {
	//     context.commit("GET_HARDWARE_INFO",val)
	// },
	// set shortcut data
	async SET_SHORTCUT_DATA(context, val) {
		try {
			// Changing the shortcut data structure
			val.forEach((item) => {
				item.icon = 'folder'
				item.pack = 'casa'
				item.visible = true
				item.selected = true
				item.extensions = null
			})
			let data = await $api.users.saveShutcutDetail(val).then(v => v.data.data);
			context.commit("SET_SHORTCUT_DATA", data)
		} catch (e) {
			console.log(e)
		}
	},

	//get shortcut data
	async GET_SHORTCUT_DATA(context, val) {
		try {
			let data = await $api.users.getShutcutDetail(val).then(v => v.data.data);
			if (!data) {
				data = []
			}
			context.commit("SET_SHORTCUT_DATA", data)
		} catch (e) {
			console.log(e)
		}
	}

}
export default actions
