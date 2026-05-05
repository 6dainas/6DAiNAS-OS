<template>
	<div class="modal-card">
		<!-- Header -->
		<header class="modal-card-head">
			<div class="is-flex-grow-1">
				<h3 class="title is-header">{{ $t('Update completed') }}</h3>
			</div>
			<b-icon class="close-button" icon="close-outline" pack="casa" @click.native="$emit('close')" />
		</header>

		<!-- Body -->
		<section class="modal-card-body">
			<div class="node-card mt-5 mb-5">

				<div
					v-if="changelogHtml"
					class="update-info-container is-size-14px"
					v-dompurify-html="changelogHtml"
				/>

				<div class="mt-2rem">
					<h3 class="title is-5 mb-2">{{ $t('Let more friends know') }}</h3>
					<div class="is-size-14px">
						{{ $t('Share 6DAiNAS-OS with friends who care about home cloud, privacy, and self-hosting.') }}
					</div>
				</div>

				<div class="buttons is-justify-content-center mb-6 mt-4">
					<ShareNetwork
						v-for="site in shareSites"
						:network="site"
						:key="site"
						:url="githubUrl"
						:title="shareTitle"
						hashtags="selfhosted,homecloud,opensource"
					>
						<b-button icon-pack="casa" :icon-left="site" :type="`is-${site}`" class="ml-3 mr-3">
							{{ $t('Share') }}
						</b-button>
					</ShareNetwork>
				</div>

				<div class="has-text-centered has-text-grey is-size-7 mb-3">
					{{ $t('UI reloads automatically in') }} {{ countdown }}s…
					<a class="ml-2" @click="reloadNow">{{ $t('Reload now') }}</a>
				</div>

			</div>
		</section>
	</div>
</template>

<script>
import { marked } from 'marked'

export default {
	name: 'UpdateCompleteModal',

	props: {
		changeLog: { type: String, default: '' },
	},

	data() {
		return {
			countdown:      10,
			countdownTimer: null,
			githubUrl:      'https://github.com/iampmpksamy/6dainas-os',
			shareTitle:     '6DAiNAS-OS — a self-hosted NAS OS built for privacy and simplicity. Check it out!',
			shareSites:     ['facebook', 'twitter', 'reddit'],
		}
	},

	computed: {
		changelogHtml() {
			return this.changeLog ? marked.parse(this.changeLog) : ''
		},
	},

	mounted() {
		this.startCountdown()
	},

	beforeDestroy() {
		clearInterval(this.countdownTimer)
	},

	methods: {
		startCountdown() {
			this.countdownTimer = setInterval(() => {
				this.countdown--
				if (this.countdown <= 0) {
					clearInterval(this.countdownTimer)
					this.reloadNow()
				}
			}, 1000)
		},

		reloadNow() {
			clearInterval(this.countdownTimer)
			location.reload()
		},
	},
}
</script>

<style lang="scss">
.update-info-container {
	overflow: hidden;
	min-height: 10rem;
	background: #f8f8f8;
	border: 1px solid rgba(0, 0, 0, 0.1);
	border-radius: 0.75rem;
	padding: 1.5rem;

	h1, h2, h3, h4, h5, h6 { font-weight: bold; margin-bottom: 0.4rem; }
	h1 { font-size: 2em; }
	h2 { font-size: 1.5em; }
	h3 { font-size: 1.17em; }
	h4 { font-size: 1em; }
	h5 { font-size: 0.83em; }
	h6 { font-size: 0.67em; }

	ul {
		margin-bottom: 0.5em;
		li { list-style: disc; margin-left: 1rem; }
	}
}
</style>
