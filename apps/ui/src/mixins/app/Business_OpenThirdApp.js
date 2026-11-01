/*
 * @LastEditors: Jerryk jerry@icewhale.org
 * @LastEditTime: 2023-02-12 18:32:17
 * @FilePath: \CasaOS-UI-0.4.2\src\mixins\app\Business_OpenThirdApp.js
 * @Description:
 *
 * Copyright (c) 2022 by IceWhale, All Rights Reserved.
 */

import { buildAppUrl } from './app_url'

export default {
	methods: {
		openAppToNewWindow(appInfo) {
			this.hasNewTag(appInfo.name) ? this.firstOpenThirdApp(appInfo) : this.openThirdApp(appInfo, true);
		},
		openThirdApp(appInfo, isNewWindows) {
			this.$messageBus('apps_open', appInfo.name);
			if (appInfo.hostname !== "" || appInfo.port !== "" || appInfo.index !== "") {
				// App-store metadata decides the scheme/host/port/path, so only ever
				// open a checked http(s) URL (never javascript: or data:).
				const url = buildAppUrl(appInfo, this.$baseIp)
				if (!url) {
					this.$buefy.toast.open({
						message: this.$t('This app has an invalid web address, so it was not opened.'),
						type: 'is-danger'
					})
					return
				}

				if (isNewWindows) {
					window.open(url, '_blank', 'noopener');
				} else {
					let html = document.createElement('a');
					html.href = url;
					html.rel = 'noreferrer';
					document.getElementById('app').appendChild(html)
					html.click();
				}
			}
		},
		async openThirdContainerByAppInfo(appInfo) {
			try {
				await this.$openAPI.appManagement.compose.setComposeAppStatus(appInfo.id, 'start')

				let allinfo = await this.$openAPI.appManagement.compose.myComposeApp(appInfo.id).then(res => {
					return res.data.data
				})
				
				let containerInfoV2 = allinfo.store_info
				let app = {
					"id": appInfo.id,
					"name": appInfo.id,
					scheme: containerInfoV2.scheme,
					hostname: containerInfoV2.hostname || this.$baseIp,
					port: containerInfoV2.port_map,
					index: containerInfoV2.index,
					image: allinfo.compose.services[appInfo.id].image,
				}

				if (allinfo.status.indexOf('running') === -1) { 
					await this.$openAPI.appManagement.compose.setComposeAppStatus(allinfo.compose.name, 'start')
					this.firstOpenThirdApp(app)
				}else{
					this.openAppToNewWindow(app)
				}
			} catch (e) {
				console.error(e);
			}

		},
		firstOpenThirdApp(appInfo) {
			this.removeIdFromSessionStorage(appInfo.name);
			// Pass only the app name; the launcher fetches the app's address from
			// the server instead of trusting details carried in the link.
			let routeUrl = this.$router.resolve({
				name: 'AppLauncherCheck',
				path: '/launch',
				query: {
					app: appInfo.name
				}
			});
			window.open(routeUrl.href, '_blank');
		}
	}
}