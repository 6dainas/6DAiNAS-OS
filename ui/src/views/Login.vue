<template>
	<div id="login-page" class="is-flex is-justify-content-center is-align-items-center ">
		<div v-if="!isLoading" class="login-panel step4 is-shadow">
			<div class="is-flex is-justify-content-center pb-3 ">
				<div class="has-text-centered">
					<b-image :src-fallback="require('@/assets/img/account/default-avatar.svg')" src="/v1/users/image?path=/var/lib/6dainas/1/avatar.png" class="is-128x128" rounded></b-image>
				</div>

			</div>
			<b-notification v-model="notificationShow" aria-close-label="Close notification" auto-close role="alert"
							type="is-danger">
				{{ message }}
			</b-notification>
			<ValidationObserver ref="observer" v-slot="{ handleSubmit }">
				<ValidationProvider v-slot="{ errors, valid }" name="User" rules="required">
					<b-field :label="$t('Username')" :message="errors"
							 :type="{ 'is-danger': errors[0], 'is-success': valid }"
							 class="mt-3">
						<b-input v-model="username" :autofocus="!username" type="text" v-on:keyup.enter.native="handleSubmit(login)"></b-input>
					</b-field>
				</ValidationProvider>
				<ValidationProvider v-slot="{ errors, valid }" name="Password" rules="required|min:5" vid="password">
					<b-field :label="$t('Password')" :message="$t(errors)"
							 :type="{ 'is-danger': errors[0], 'is-success': valid }" class="mt-2">
						<b-input v-model="password" :autofocus="username" password-reveal
								 type="password" v-on:keyup.enter.native="handleSubmit(login)"></b-input>
					</b-field>
				</ValidationProvider>
				<b-button class="mt-5" expanded rounded type="is-primary" @click="handleSubmit(login)">{{ $t('Login') }}
				</b-button>
			</ValidationObserver>
		</div>
	</div>
</template>

<script>
import {ValidationObserver, ValidationProvider} from "vee-validate";
import "@/plugins/vee-validate";

export default {

	name: "login-page",
	data() {
		return {
			username: '',
			password: '',
			isLoading: false,
			message: "",
			notificationShow: false,
		}
	},
	components: {
		ValidationObserver,
		ValidationProvider,
	},
	beforeMount() {
		// Pre-fill username from non-sensitive display cache (profile, not token).
		try {
			const stored = JSON.parse(localStorage.getItem('user') || '{}')
			this.username = stored.username || ''
		} catch (_) {}
	},
	mounted() {
		document.querySelector('.modal.is-active ')?.remove();
	},

	methods: {
		async login() {
			try {
				const userRes  = await this.$api.users.login(this.username, this.password)
				const userData  = userRes.data.data.user
				const tokenData = userRes.data.data.token

				// Tokens are httpOnly cookies — server set them in Set-Cookie headers.
				// Store only the non-sensitive profile for display and role hydration.
				this.$store.commit("SET_USER", userData)
				this.$store.commit("SET_ACCESS_TOKEN",  tokenData.access_token)
				this.$store.commit("SET_REFRESH_TOKEN", tokenData.refresh_token)
				this.$store.commit("SET_AUTHENTICATED", true)
				// Mark auth check complete — the pre-mount checkAuth may have set it to
				// false (user wasn't logged in), but a successful login supersedes that.
				this.$store.commit("SET_AUTH_CHECKED", true)
				console.log('[Auth] Login success — authenticated=true, authChecked=true')

				// Fetch real version in background (non-blocking).
				this.$api.sys.getVersion().then(v => {
					const ver = v?.data?.data?.current_version
					if (ver) localStorage.setItem("version", ver)
				}).catch(() => {})

				this.$router.push("/")
			} catch (err) {
				this.message = this.$t(err?.response?.data?.message || 'Login failed')
				this.notificationShow = true
			}
		}
	}
}
</script>

<style lang="scss">
#login-page {
	height: calc(100% - 5.5rem);
	position: relative;
	z-index: 500;

	.login-panel {
		text-align: left;
		background: rgba(255, 255, 255, 0.46);
		backdrop-filter: blur(1rem);
		border-radius: 8px;
		padding: 2.5rem 4rem;

		.label {
			color: #dfdfdf;
		}

		.input {
			background: rgba(255, 255, 255, 0.32);
			border-color: transparent;
		}

		&.step1 {
			padding: 4rem 6rem;
		}

		&.step2 {
			padding: 2.5rem 4rem;
			width: 32rem;
		}

		&.step3 {
			padding: 4rem 8rem;
		}

		&.step4 {
			width: 28rem;
		}
	}
}

@media screen and (max-width: 480px) {
	.login-panel {
		text-align: left;
		background: rgba(255, 255, 255, 0.46);
		backdrop-filter: blur(1rem);
		border-radius: 8px;
		margin: 0 2rem;
		padding: 2rem !important;

		.label {
			color: #dfdfdf;
		}

		.input {
			background: rgba(255, 255, 255, 0.32);
			border-color: transparent;
		}

		.is-128x128 {
			height: 96px;
			width: 96px;
		}

		.is-3 {
			font-size: 1.5rem;
		}

		&.step1 {
			.is-2 {
				font-size: 1.5rem;
			}

			.subtitle {
				font-size: 1rem;
			}
		}

		&.step3 {
			padding: 4rem !important;
		}
	}
}
</style>