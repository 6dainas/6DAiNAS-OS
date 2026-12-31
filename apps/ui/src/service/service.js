import axios from 'axios'
import router from '@/router'
import store from '@/store'
import { requestTokens } from '@/service/session'
// import { ToastProgrammatic as Toast } from 'buefy'


const axiosBaseURL = ``

//Create a axios instance, And set timeout to 30s
const instance = axios.create({
	baseURL: axiosBaseURL,
	timeout: 60000,
	headers: {
		"Content-Type": "application/json",
	},
	withCredentials: false,
});

const getLangFromBrowser = () => {
	let lang = navigator.language || navigator.userLanguage;
	lang = lang.toLowerCase().replace("-", "_");
	return lang
}

const getInitLang = () => {
	const lang = localStorage.getItem('lang') || getLangFromBrowser()
	return lang
}


// Interception before request initiation
instance.interceptors.request.use(
	(config) => {
		config.headers.common["Language"] = getInitLang()
		const token = localStorage.getItem("access_token")
		const rtoken = localStorage.getItem("refresh_token")
		if (token) {
			config.headers.Authorization = token
			store.commit("SET_ACCESS_TOKEN", token);
			store.commit("SET_REFRESH_TOKEN", rtoken);
		}
		return config;
	}, (error) => {
		// Do something with request error
		return Promise.reject(error)
	}
)

// Response interception

// A 401 on these is their answer, not an expired access token.
const NO_REFRESH = /\/users\/(?:login|register|refresh|logout)$/

// The refresh that is running, shared by every request that needs it.
let refreshing = null

function refreshSession() {
	if (!refreshing) {
		refreshing = requestTokens(localStorage.getItem("refresh_token")).then((tokens) => {
			localStorage.setItem("access_token", tokens.access_token);
			localStorage.setItem("refresh_token", tokens.refresh_token);
			localStorage.setItem("expires_at", tokens.expires_at);
			store.commit("SET_ACCESS_TOKEN", tokens.access_token);
			store.commit("SET_REFRESH_TOKEN", tokens.refresh_token);
			return tokens.access_token
		}).catch((error) => {
			// Clears the session and goes on to the login page.
			router.replace({ path: '/logout' }).catch(() => {})
			throw error
		}).finally(() => {
			refreshing = null
		})
	}
	return refreshing
}

instance.interceptors.response.use(
	response => response,
	async (error) => {
		const config = error?.config
		if (error?.response?.status !== 401 || !config || config.retriedAfterRefresh || NO_REFRESH.test(config.url)) {
			return Promise.reject(error)
		}
		let token
		try {
			token = await refreshSession()
		} catch (refreshError) {
			console.error(refreshError)
			// The caller gets its own 401, so it can stop waiting.
			return Promise.reject(error)
		}
		// Only once: a new token that is refused too must not loop.
		config.retriedAfterRefresh = true
		config.headers.Authorization = token
		return instance(config)
	}
)

const testVisionNum = (prefix) => {
	// default version number is /v1
	if (/^http/.test(prefix) || /^\/v[2-9]/.test(prefix)) {
		return prefix
	} else {
		return `/v1${prefix}`
	}
}

const CancelToken = axios.CancelToken;
// Wrapping of axios by request type
const api = {

	get(url, data, _this) {
		url = testVisionNum(url)
		if (_this) {
			return instance.get(url, {
				params: data,
				cancelToken: new CancelToken(function executor(c) {
					_this.cancelRequest = c
				})
			})
		} else {
			return instance.get(url, {
				params: data
			})
		}

	},
	post(url, data, config) {
		url = testVisionNum(url)
		return instance.post(url, data, config)
	},
	put(url, data) {
		url = testVisionNum(url)
		return instance.put(url, data)
	},
	delete(url, data) {
		url = testVisionNum(url)
		return instance.delete(url, { data: data })
	},
	patch(url, data) {
		url = testVisionNum(url)
		return instance.patch(url, data)
	},
}
export { api, instance }
