<template>
	<div class="modal-card update-modal-card">
		<!-- Header -->
		<header class="modal-card-head">
			<div class="is-flex-grow-1">
				<h3 class="title is-header">
					<span v-if="phase === 'updating'">{{ $t('Updating 6DAiNAS-OS') }}</span>
					<span v-else>{{ $t('System Update') }}</span>
				</h3>
			</div>
			<b-icon
				v-if="phase !== 'updating'"
				class="close-button"
				icon="close-outline"
				pack="casa"
				@click.native="$emit('close')"
			/>
		</header>

		<!-- Body -->
		<section class="modal-card-body">

			<!-- Loading version info -->
			<div v-if="phase === 'loading'" class="has-text-centered py-6">
				<b-loading :is-full-page="false" :active="true" />
				<p class="mt-4 has-text-grey">{{ $t('Checking for updates…') }}</p>
			</div>

			<!-- Version info -->
			<div v-else-if="phase === 'ready'" class="version-info-block">
				<div class="version-row">
					<span class="version-label">{{ $t('Current version') }}</span>
					<span class="tag is-light version-tag">{{ versionInfo.current || '—' }}</span>
				</div>
				<div class="version-row">
					<span class="version-label">{{ $t('Latest version') }}</span>
					<span class="tag is-primary version-tag">{{ versionInfo.latest || '—' }}</span>
					<span v-if="versionInfo.update_available" class="tag is-warning ml-2">{{ $t('Update available') }}</span>
					<span v-else class="tag is-success ml-2">{{ $t('Up to date') }}</span>
				</div>

				<div v-if="versionInfo.change_log || changeLog" class="changelog-box mt-4">
					<div class="is-size-14px" v-dompurify-html="activeChangelogHtml"></div>
				</div>

				<div v-if="fetchError" class="notification is-warning is-light mt-3 py-2">
					{{ $t('Could not reach update server — version info may be outdated.') }}
				</div>
			</div>

			<!-- Updating: inline progress -->
			<div v-else-if="phase === 'updating'">
				<update-progress @complete="onUpdateComplete" @failed="onUpdateFailed" />
			</div>

			<!-- Failed -->
			<div v-else-if="phase === 'failed'" class="has-text-centered py-5">
				<b-icon icon="alert-circle-outline" pack="mdi" type="is-danger" size="is-large" />
				<p class="mt-3 has-text-danger has-text-weight-semibold">
					{{ $t('Update failed — your system has been rolled back.') }}
				</p>
				<p v-if="failureMsg" class="is-size-14px has-text-grey mt-2">{{ failureMsg }}</p>
			</div>

		</section>

		<!-- Footer -->
		<footer class="modal-card-foot is-flex is-align-items-center">
			<div class="is-flex-grow-1" />

			<template v-if="phase === 'ready'">
				<b-button
					v-if="versionInfo.update_available"
					:label="$t('Upgrade Now')"
					rounded
					type="is-primary"
					@click="startUpdate"
				/>
				<b-button v-else :label="$t('Close')" rounded @click="$emit('close')" />
			</template>

			<template v-if="phase === 'failed'">
				<b-button :label="$t('Retry')" rounded type="is-warning" @click="startUpdate" class="mr-2" />
				<b-button :label="$t('Close')" rounded @click="$emit('close')" />
			</template>
		</footer>
	</div>
</template>

<script>
import { marked } from 'marked'
import UpdateProgress from './UpdateProgress.vue'

export default {
	name: 'UpdateModal',
	components: { UpdateProgress },

	props: {
		changeLog: { type: String, default: '' },
	},

	data() {
		return {
			phase: 'loading',  // loading | ready | updating | failed
			versionInfo: { current: '', latest: '', update_available: false, change_log: '' },
			fetchError: false,
			failureMsg: '',
		}
	},

	computed: {
		activeChangelogHtml() {
			const src = this.versionInfo.change_log || this.changeLog || ''
			return marked.parse(src)
		},
	},

	async mounted() {
		await this.fetchVersionInfo()
	},

	methods: {
		async fetchVersionInfo() {
			this.phase = 'loading'
			this.fetchError = false
			try {
				const res = await this.$api.sys.getVersionInfo()
				if (res?.data?.data) {
					this.versionInfo = {
						current:          res.data.data.current          || '',
						latest:           res.data.data.latest           || '',
						update_available: !!res.data.data.update_available,
						change_log:       res.data.data.change_log       || '',
					}
				}
			} catch {
				this.fetchError = true
			}
			this.phase = 'ready'
		},

		async startUpdate() {
			this.phase = 'updating'
			try {
				const res = await this.$api.sys.triggerUpdate()
				// If the backend couldn't write the progress file it returns success≠0.
				// Transition to 'failed' immediately so the user sees an actionable error
				// rather than "Initializing 0%" forever.
				if (res?.data?.success !== 0) {
					const msg = res?.data?.message || 'Update initialisation failed — check system logs.'
					this.failureMsg = msg
					this.phase = 'failed'
				}
			} catch (e) {
				// Network-level failure (service down, auth expired, etc.)
				console.warn('[6DAiNAS] triggerUpdate network error:', e)
				this.failureMsg = 'Could not reach the update service — please try again.'
				this.phase = 'failed'
			}
		},

		onUpdateComplete() {
			localStorage.setItem('is_update', 'true')
			this.$emit('close')
			this.$router.replace({ path: '/logout' })
		},

		onUpdateFailed(msg) {
			this.failureMsg = msg || ''
			this.phase = 'failed'
		},
	},
}
</script>

<style lang="scss" scoped>
.update-modal-card {
	min-width: 480px;
	max-width: 620px;
}
.version-info-block { padding: 0.25rem 0; }
.version-row {
	display: flex;
	align-items: center;
	gap: 0.5rem;
	margin-bottom: 0.65rem;
}
.version-label {
	width: 145px;
	font-size: 0.875rem;
	color: #888;
	flex-shrink: 0;
}
.version-tag { font-family: monospace; }

.changelog-box {
	overflow-y: auto;
	max-height: 210px;
	background: #f8f8f8;
	border: 1px solid rgba(0, 0, 0, 0.08);
	border-radius: 0.75rem;
	padding: 1rem 1.25rem;

	h1, h2, h3, h4, h5, h6 { font-weight: bold; margin-bottom: 0.3rem; }
	h1 { font-size: 1.35em; }
	h2 { font-size: 1.15em; }
	h3 { font-size: 1em; }
	ul li { list-style: disc; margin-left: 1rem; }
}
</style>
