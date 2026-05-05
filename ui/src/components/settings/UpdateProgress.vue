<template>
	<div class="update-progress-container">

		<!-- Status header row -->
		<div class="progress-header mb-3">
			<span :class="['status-badge', 'tag', statusTagType]">{{ statusLabel }}</span>
			<span class="progress-pct ml-2 has-text-weight-semibold">{{ status.progress }}%</span>
		</div>

		<!-- Progress bar -->
		<b-progress
			:value="status.progress"
			:max="100"
			:type="progressBarType"
			size="is-medium"
			show-value
			format="percent"
		/>

		<!-- Reconnecting notice -->
		<div v-if="reconnecting" class="notification is-warning is-light py-2 mt-3 is-size-7">
			{{ $t('Reconnecting to service… this is normal during restart.') }}
		</div>

		<!-- Log output -->
		<div class="log-box mt-4" ref="logBox">
			<div
				v-for="(line, i) in status.logs"
				:key="i"
				:class="['log-line', lineClass(line)]"
			>
				<span class="log-prefix">›</span> {{ line }}
			</div>
			<div v-if="status.logs.length === 0" class="log-line has-text-grey">
				{{ $t('Waiting for update progress…') }}
			</div>
		</div>

		<!-- Success / fail overlays -->
		<div v-if="status.status === 'success'" class="success-notice notification is-success is-light mt-4 has-text-centered">
			<b-icon icon="check-circle-outline" pack="mdi" />
			{{ $t('Update complete! Restarting in') }} {{ restartCountdown }}s…
		</div>

		<div v-if="status.status === 'failed'" class="notification is-danger is-light mt-4">
			<b-icon icon="alert-circle-outline" pack="mdi" />
			{{ $t('Update failed. System rolled back to previous version.') }}
		</div>

	</div>
</template>

<script>
const POLL_INTERVAL_MS  = 1000
const MAX_ERRORS_BEFORE_RECONNECT_MSG = 3
const RESTART_COUNTDOWN = 5   // seconds to wait after 'success' before emitting 'complete'

export default {
	name: 'UpdateProgress',

	data() {
		return {
			status: {
				status:   'downloading',
				progress: 0,
				logs:     [],
			},
			pollTimer:        null,
			consecutiveErrors: 0,
			reconnecting:     false,
			restartCountdown: RESTART_COUNTDOWN,
			countdownTimer:   null,
		}
	},

	computed: {
		statusLabel() {
			const labels = {
				downloading: this.$t('Downloading'),
				installing:  this.$t('Installing'),
				restarting:  this.$t('Restarting services'),
				success:     this.$t('Complete'),
				failed:      this.$t('Failed'),
				idle:        this.$t('Initializing'),
			}
			return labels[this.status.status] || this.status.status
		},

		statusTagType() {
			const map = {
				downloading: 'is-info',
				installing:  'is-warning',
				restarting:  'is-primary',
				success:     'is-success',
				failed:      'is-danger',
				idle:        'is-light',
			}
			return map[this.status.status] || 'is-light'
		},

		progressBarType() {
			if (this.status.status === 'success') return 'is-success'
			if (this.status.status === 'failed')  return 'is-danger'
			return 'is-primary'
		},
	},

	mounted() {
		this.startPolling()
	},

	beforeDestroy() {
		this.stopPolling()
	},

	methods: {
		startPolling() {
			this.pollTimer = setInterval(this.poll, POLL_INTERVAL_MS)
		},

		stopPolling() {
			if (this.pollTimer) {
				clearInterval(this.pollTimer)
				this.pollTimer = null
			}
		},

		async poll() {
			try {
				const res = await this.$api.sys.getUpdateStatus()
				this.consecutiveErrors = 0
				this.reconnecting = false

				if (!res?.data?.data) return

				this.status = res.data.data
				this.$nextTick(this.scrollLogs)

				if (this.status.status === 'success') {
					this.stopPolling()
					this.startRestartCountdown()
				} else if (this.status.status === 'failed') {
					this.stopPolling()
					const lastLog = (this.status.logs || []).slice(-1)[0] || ''
					this.$emit('failed', lastLog)
				}
			} catch {
				this.consecutiveErrors++
				if (this.consecutiveErrors >= MAX_ERRORS_BEFORE_RECONNECT_MSG) {
					this.reconnecting = true
				}
				// Keep polling — service is probably restarting
			}
		},

		startRestartCountdown() {
			this.restartCountdown = RESTART_COUNTDOWN
			this.countdownTimer = setInterval(() => {
				this.restartCountdown--
				if (this.restartCountdown <= 0) {
					clearInterval(this.countdownTimer)
					this.$emit('complete')
				}
			}, 1000)
		},

		scrollLogs() {
			const box = this.$refs.logBox
			if (box) box.scrollTop = box.scrollHeight
		},

		lineClass(line) {
			if (!line) return ''
			const l = line.toLowerCase()
			if (l.includes('error') || l.includes('fail') || l.includes('rolled back')) return 'is-danger-text'
			if (l.includes('success') || l.includes('complete') || l.includes('installed')) return 'is-success-text'
			if (l.includes('warning') || l.includes('warn')) return 'is-warning-text'
			return ''
		},
	},
}
</script>

<style lang="scss" scoped>
.update-progress-container {
	padding: 0.5rem 0;
}

.progress-header {
	display: flex;
	align-items: center;
}

.progress-pct {
	font-size: 0.9rem;
	color: #555;
}

.log-box {
	background: #1a1a2e;
	border-radius: 0.6rem;
	padding: 0.75rem 1rem;
	max-height: 200px;
	overflow-y: auto;
	font-family: 'Courier New', Courier, monospace;
	font-size: 0.8rem;
}

.log-line {
	color: #e2e2e2;
	line-height: 1.5;
	word-break: break-word;
}

.log-prefix {
	color: #888;
	margin-right: 0.35rem;
	user-select: none;
}

.is-danger-text  { color: #ff6b6b; }
.is-success-text { color: #69db7c; }
.is-warning-text { color: #ffd43b; }

.success-notice {
	border-radius: 0.6rem;
}
</style>
