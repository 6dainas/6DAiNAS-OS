<template>
	<div id="app" :class="{'is-dark-bg':$route.meta.showBackground}" class="is-flex is-flex-direction-column" :style="{'--vh': vh}" >
		<template v-if="$route.meta.showBackground">
			<!-- Background Layer Start -->
			<casa-wallpaper :animate="isWelcome?initAni:noneAni"></casa-wallpaper>
			<!-- Background Layer End -->

			<div class="base-bar is-flex"
				 style="background: linear-gradient(180deg, rgba(0, 0, 0, 0) 0%, #000000 100%);">
				<!-- BrandBar Start -->
				<brand-bar v-if="!$store.state.isMobile && $router.currentRoute.path === '/'"
						   v-animate-css="brandAni"></brand-bar>
				<!-- BrandBar End -->
				<!-- ContactBar Start -->
				<contact-bar v-if="!$store.state.isMobile && $router.currentRoute.path === '/'"
							 v-animate-css="contactAni"></contact-bar>
				<!-- ContactBar End -->
			</div>

		</template>

		<!-- Onboarding Modal Start -->
		<onboarding-modal v-if="showOnboarding" @done="onOnboardingDone"></onboarding-modal>
		<!-- Onboarding Modal End -->

		<!-- Router View Start -->
		<router-view/>
		<!-- Router View End -->

	</div>
</template>

<script>
import BrandBar       from './components/BrandBar.vue'
import ContactBar     from './components/ContactBar.vue'
import CasaWallpaper  from './components/wallpaper/CasaWallpaper.vue'
import OnboardingModal from './components/OnboardingModal.vue'
import {mixin}        from './mixins/mixin';

const customIconConfig = {
	customIconPacks: {
		'casa': {
			sizes: {
				'default': 'is-size-4',
				'is-20': 'is-size-5',
				'is-small': '',
				'is-medium': 'is-size-3',
				'is-large': 'is-size-1'
			},
			iconPrefix: 'casa-',
			internalIcons: {
				'check': 'checkmark',
				'information': 'information',
				'check-circle': 'checkmark-circle-outline',
				'alert': 'alert',
				'alert-circle': 'alert',
				'arrow-up': 'arrow-up',
				'chevron-right': 'arrow-right',
				'chevron-left': 'arrow-back',
				'chevron-down': 'arrow-down',
				'eye': 'eye',
				'eye-off': 'eye-off',
				'menu-down': 'arrow-dropdown',
				'menu-up': 'arrow-dropup',
				'close-circle': 'close-circle-outline'
			}
		},
	}
}

export default {
	components: {
		BrandBar,
		ContactBar,
		CasaWallpaper,
		OnboardingModal
	},
	mixins: [mixin],
	data() {
		return {
			//isLoading: true,
			steps: [],
			noneAni: {
				classes: 'fadeIn',
				duration: 500
			},
			initAni: {
				classes: 'zoomOutIn',
				duration: 2500
			},
			brandAni: {
				classes: "fadeInLeft",
				duration: 700
			},
			contactAni: {
				classes: "fadeInRight",
				duration: 700
			},
			"vh": "0px",
		}
	},

	computed: {
		isLoading() {
			return this.$store.state.siteLoading
		},
		isWelcome() {
			return this.$store.state.needInitialization
		},
		showOnboarding() {
			// Use cookie-based auth state (null=checking, true=logged in, false=not)
			return !this.$store.state.onboardingCompleted &&
				this.$store.state.authenticated === true
		},
	},

	created() {
		console.log(`%c
_____             _____ _____
|     |___ ___ ___|     |   __|
|   --| .'|_ -| .'|  |  |__   |
|_____|__,|___|__,|_____|_____|
-- Made by 6DAiNAS --
`, `font-family: monospace`);

		this.$buefy.config.setOptions(customIconConfig)
		this.loadUser()
	},
	mounted() {
		this.setInitLang();
		window.addEventListener('resize', this.onWindowResize);
		this.onWindowResize();
		let vh = window.innerHeight * 0.01;
		this["vh"] = `${vh}px`;
	},
	methods: {
		async loadUser() {
			// Cookie-based auth: always attempt to fetch user.
			// service.js withCredentials:true sends httpOnly cookies automatically.
			// The router's ensureAuthChecked() handles the SET_AUTHENTICATED commit;
			// this call re-syncs the user profile on every page load.
			try {
				const res = await this.$api.users.getUserInfo()
				if (!res?.data?.data) return
				this.$store.commit('SET_USER', res.data.data)
				this.$store.commit('SET_AUTHENTICATED', true)
			} catch (_) {
				// 401/network — interceptor handles refresh; unauthenticated state
				// handled by router guard.  No action needed here.
			}
		},
		onOnboardingDone() {
			this.$store.commit('SET_ONBOARDING_COMPLETED', true)
		},
		setInitLang() {
			let lang = localStorage.getItem('lang') ? localStorage.getItem('lang') : this.getLangFromBrowser()
			lang = lang.includes("_") ? lang : "en_us";
			this.setLang(lang);
		},
		/**
		 * @description: Handle on Window reize
		 * @return {*}
		 */
		onWindowResize() {
			const isMobile = document.body.clientWidth < 480
			this.$store.commit('SET_IS_MOBILE', isMobile)
		},
	},
	sockets: {
		connect() {
			console.log('socket connected');
		},

	},
}
</script>

<style lang="scss" scoped>
#app {
	width: 100vw;
	height: 100dvh;
	font-weight: 400;
	font-size: 0.875rem;
	-webkit-font-smoothing: antialiased;
	-moz-osx-font-smoothing: grayscale;
	color: #2c3e50;
	overflow-y: hidden;

	&.is-dark-bg {
		background-color: #000;
	}

	& .base-bar {
		position: fixed;
		bottom: 0;
		z-index: 10;
	}
}
</style>
