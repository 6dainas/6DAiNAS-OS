<template>
	<div class="modal-card app-risk-modal">
		<header class="modal-card-head">
			<div class="is-flex-grow-1">
				<h3 class="title is-header">{{ $t('This app asks for more access than most apps') }}</h3>
			</div>
		</header>
		<section class="modal-card-body is-size-14px">
			<p class="mb-2">{{ $t('If you install it, it gets:') }}</p>
			<ul class="mb-4">
				<li v-for="risk in risks" :key="risk.code">
					{{ $t(risk.text) }}<template v-if="risk.details.length">: <code>{{ risk.details.join(', ') }}</code></template>
				</li>
			</ul>
			<p>{{ $t('Install it only if you trust its maker. A fault in the app, or an attacker who gets into it, could reach the rest of this NAS.') }}</p>
		</section>
		<footer class="modal-card-foot is-flex is-justify-content-flex-end">
			<b-button rounded size="is-small" @click="$emit('close')">{{ $t('Cancel') }}</b-button>
			<b-button rounded size="is-small" type="is-primary" @click="accept">{{ $t('Install anyway') }}</b-button>
		</footer>
	</div>
</template>

<script>
/** Names the extra access an app asks for before it is installed (#38). */
export default {
	name: 'AppRiskModal',
	props: {
		risks: {
			type: Array,
			required: true
		}
	},
	methods: {
		accept() {
			this.$emit('submit')
			this.$emit('close')
		}
	}
}
</script>

<style lang="scss" scoped>
.app-risk-modal {
	width: 26.5rem;
	max-width: 100%;

	.modal-card-body {
		line-height: 1.5;
	}

	ul {
		list-style: disc;
		padding-left: 1.25rem;
	}

	code {
		padding: 0;
		background: none;
		color: inherit;
		overflow-wrap: anywhere;
	}
}
</style>
