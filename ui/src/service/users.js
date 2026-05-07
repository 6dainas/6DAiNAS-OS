import { api } from "./service.js";

const PREFIX = "/users"
const PREFIX2 = "/v2/users"

const users = {
	// get all user name [OK]
	getAllUserName() {
		return api.get(`${PREFIX}/name`);
	},

	// delete all user [NOT USE]
	deleteAllUser() {
		return api.delete(`${PREFIX}`);
	},
	// get user status [OK]
	getUserStatus() {
		return api.get(`${PREFIX}/status`);
	},


	// get user current info [OK]
	getUserInfo() {
		return api.get(`${PREFIX}/current`);
	},
	// set user current info [OK]
	setUserInfo(data) {
		return api.put(`${PREFIX}/current`, data);
	},
	// change user password [OK]
	changePassword(data) {
		return api.put(`${PREFIX}/current/password`, data);
	},

	getLinkAppDetail() {
		return api.get(`${PREFIX}/current/custom/link`);
	},

	saveLinkAppDetail(data) {
		return api.post(`${PREFIX}/current/custom/link`, data);
	},

	// delete user [NOT USE]
	deleteUser(id) {
		return api.delete(`${PREFIX}/${id}`);
	},

	// get user image [NOT USE]
	getUserImage(path) {
		return api.get(`${PREFIX}/image`, {
			path: path
		});
	},

	// create or update user image from upload
	setUserImage(key, data) {
		return api.put(`${PREFIX}/current/image/${key}`, data);
	},

	// delete user image [NOT USE]
	deleteUserImage(path) {
		return api.delete(`${PREFIX}/current/image`, {
			path: path
		});
	},


	// get custom storage [OK]
	// free store GET
	getCustomStorage(key) {
		return api.get(`${PREFIX}/current/custom/${key}`);
	},

	// set or update custom storage  [OK]
	// free store POST
	setCustomStorage(key, data) {
		return api.post(`${PREFIX}/current/custom/${key}`, data);
	},

	// delete custom storage  [NOT USE]
	deleteCustomStorage(key) {
		return api.delete(`${PREFIX}/current/custom/${key}`);
	},

	// get user info by user name  [NOT USE]
	getUserInfoByName(username) {
		return api.get(`${PREFIX}/${username}`);
	},


	// init — first-time setup; creates the first admin user and returns JWT tokens.
	// Only succeeds when no users exist (409 Conflict otherwise).
	init(username, password) {
		return api.post(`${PREFIX}/init`, {
			username: username,
			password: password,
		});
	},

	// register [OK] — legacy key-based flow (key obtained from /status)
	register(username, password, key) {
		return api.post(`${PREFIX}/register`, {
			username: username,
			password: password,
			key: key
		});
	},

	// login [OK]
	login(username, password) {
		return api.post(`${PREFIX}/login`, {
			username: username,
			password: password
		});
	},

	// refresh token — body is optional; server reads httpOnly cookie as fallback
	refreshToken(refresh_token) {
		return api.post(`${PREFIX}/refresh`, refresh_token ? { refresh_token } : {});
	},

	// logout — server expires all httpOnly session cookies
	logout() {
		return api.post(`${PREFIX}/logout`, {});
	},

	// get shutcut [OK]
	getShutcutDetail() {
		return api.get(`${PREFIX}/current/custom/shortcut`);
	},

	// save shutcut [OK]
	saveShutcutDetail(data) {
		return api.post(`${PREFIX}/current/custom/shortcut`, data);
	},

	// get YSK notification cards
	getLetter() {
		return api.get('/v2/message_bus/ysk');
	},

	// dismiss a YSK notification card by id
	delLetter(uuid) {
		return api.delete(`/v2/message_bus/ysk/${uuid}`);
	},

	// save user avatar
	saveAvatar(data) {
		return api.put(`${PREFIX}/avatar`, data);
	},

	// submit onboarding data (backend persistence + marks onboarding_completed = true)
	onboarding(data) {
		return api.post(`${PREFIX}/onboarding`, data);
	},

	// create a new user (ADMIN only)
	createUser(data) {
		return api.post(`${PREFIX}`, data);
	},

}

export default users;
