<template>
	<div class="modal-card">
		<!-- Modal-Card Header Start -->
		<header class="modal-card-head">
			<div class="is-flex-grow-1">
				<h3 class="title is-header">{{ $t('Edit Web UI port') }}</h3>
			</div>
			<CloseButton @click="$emit('close')" />
		</header>
		<!-- Modal-Card Header End -->
		<!-- Modal-Card Body Start -->
		<section class="modal-card-body ">
			<b-field :message="errors" :type="errorType" class="has-text-light mb-0" expanded>
				<b-input ref="finput" v-model="port" type="number" v-on:keyup.enter.native="savePort" @input="checkPort"></b-input>
			</b-field>
		</section>
		<!-- Modal-Card Body End -->
		<!-- Modal-Card Footer Start-->
		<footer class="modal-card-foot is-flex is-align-items-center">
			<div class="is-flex-grow-1"></div>
			<div>
				<b-button :label="$t('Cancel')" rounded @click="$emit('close')" />
				<b-button :label="$t('Submit')" expaned rounded type="is-primary" @click="savePort" />
			</div>
		</footer>
		<!-- Modal-Card Footer End -->
		<b-loading v-model="isLoading" :is-full-page="false"></b-loading>
	</div>
</template>

<script>
import { apiErrorMessage } from '@/service/errors'

export default {
	name: "port-panel",
	data() {
		return {
			timer: 0,
			isLoading: false,
			confirmation: "",
			message: "",
			notificationShow: false,
			port: this.initPort,
			errorType: "is-success",
			errors: ""
		}
	},
	props: {
		initPort: {
			type: String,
			default: "0"
		},
	},

	mounted() {
		this.$nextTick(() => {
			this.$refs.finput.getElement().select();
		})
	},

	methods: {
		checkPort() { 
			if(this.port < 80 || this.port > 65535) {
				this.errorType = "is-danger"
				this.errors = this.$t('Port range is 80-65535')
				return false;
			}
			this.errorType = "is-success";
			this.errors = "";
			return true;
		},
		savePort() {
			this.isLoading = true;
			if (!this.checkPort()) {
				this.isLoading = false;
				return
			}
			this.$messageBus('dashboardsetting_webuiport', this.port.toString())
			this.$api.sys.editServerPort({ port: this.port }).then(res => {

				if (res.data.success == 200) {
					this.errorType = "is-success";
					this.errors = "";
					// this.$api.sys.stopCasaOS();
					this.checkUpdate();
				} else {
					this.isLoading = false;
					this.errorType = "is-danger"
					this.errors = res.data.message
				}
			}).catch(err => {
				this.isLoading = false;
				this.errorType = "is-danger"
				this.errors = apiErrorMessage(err)
			})
		},
		checkUpdate() {
			// The setting is the plain HTTP port: a page opened over HTTPS
			// keeps its address.
			if (this.$protocol === 'https:') {
				window.location.reload();
				return;
			}
			this.timer = setInterval(() => {
				const url = `${this.$protocol}//${this.$baseIp}:${this.port}`
				// Another port is another origin, so the answer can't be
				// read; getting one shows the UI has moved.
				fetch(`${url}/ping`, {mode: 'no-cors', cache: 'no-store'}).then(() => {
					clearInterval(this.timer);
					window.open(url, '_self');
				}).catch(() => {})
			}, 1000)
		},
	},
	destroyed() {
		clearInterval(this.timer);
	},
}
</script>