import $api from "@/service/api.js";

const actions = {
  /**
   * checkAuth: validate the session by calling GET /v1/users/current.
   * The server authenticates via the httpOnly access-token cookie.
   * On success: populates user store and sets authenticated=true.
   * On failure: sets authenticated=false (router guard redirects to /login).
   * Called once per page load from the router beforeEach guard.
   */
  async checkAuth({ commit }) {
    try {
      const res = await $api.users.getUserInfo()
      if (res?.data?.data) {
        commit('SET_USER', res.data.data)
        commit('SET_AUTHENTICATED', true)
      } else {
        commit('SET_AUTHENTICATED', false)
      }
    } catch (_) {
      // 401 → service.js interceptor tries to refresh; if that also fails,
      // logout() is called which sets authenticated=false and redirects.
      // Any other error (network, 5xx) → treat as unauthenticated.
      commit('SET_AUTHENTICATED', false)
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
