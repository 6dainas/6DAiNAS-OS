<template>
	<div class="modal-card">
		<!-- Modal-Card Header Start -->
		<header class="modal-card-head">
			<div class="is-flex-grow-1">
				<h3 class="title is-header">{{ $t('New Folder') }}</h3>
			</div>
			<b-icon class="close-button" icon="close-outline" pack="casa" @click.native="$emit('close');" />
		</header>
		<!-- Modal-Card Header End -->
		<!-- Modal-Card Body Start -->
		<section class="modal-card-body ">
			<div class="node-card">
				<div class="cover is-flex is-justify-content-center is-align-items-center">
					<div class="folder-cover">
						<img :src="require('@/assets/img/filebrowser/folder-default.svg')" alt="folder"
							class="folder-icon" />
					</div>
				</div>
				<b-field :message="errors" :type="errorType" class="mb-3 mt-5 has-text-light" expanded>
					<b-input v-model="folderName" v-on:keyup.enter.native="createFolder" ref="inputs"
						@input.native="folderName = folderName.replace(/\//g, '')"></b-input>
				</b-field>
				<div class="notification pl-4 pri-height">
					<b-field>
						<b-checkbox v-show="isRootorDATA" v-model="shortcut" type="is-info">
							{{ $t('Add a shortcut') }}
						</b-checkbox>
					</b-field>
					<b-field>
						<b-checkbox v-model="shared" type="is-info">
							{{ $t('Shared') }}
						</b-checkbox>
					</b-field>
				</div>

			</div>

		</section>
		<!-- Modal-Card Body End -->
		<!-- Modal-Card Footer Start-->
		<footer class="modal-card-foot is-flex is-align-items-center">
			<div class="is-flex-grow-1"></div>
			<div>
				<b-button :label="$t('Submit')" :loading="isloading" expaned rounded type="is-primary"
					@click="createFolder" />
			</div>
		</footer>
		<!-- Modal-Card Footer End -->
	</div>
</template>

<script>
import { mixin } from '@/mixins/mixin';
import path from 'path'

export default {
	mixins: [mixin],
	props: {
		currentPath: String
	},
	data() {
		return {
			folderName: 'New Folder',
			errorType: "is-success",
			errors: "",
			shortcut: false,
			shared: false,
			isloading: false,
		}
	},
	computed: {
		isRootorDATA() {
			return this.currentPath === '/' || this.currentPath === '/DATA'
		}
	},
	mounted() {
		this.isRootorDATA ? this.shortcut = true : this.shortcut = false;
		this.$nextTick(() => {
			this.$refs.inputs.getElement().select();
		})
	},
	methods: {

		async createFolder() {
			this.isloading = true

			// shortcut
			// src/components/filebrowser/components/ActionButton.vue:121
			let newPath = path.join(this.currentPath, this.folderName)

			this.$api.folder.create(newPath).then(async (res) => {
				if (res.data.success === 0) {
					try {
						if (this.shortcut) {
							let shortcut = this.$store.state['shortcutData'] || []
							shortcut.push({ name: this.folderName, path: newPath, type: 'folder' })
							await this.$store.dispatch('SET_SHORTCUT_DATA', shortcut);
						}
						if (this.shared) {
							await this.$api.samba.createShare([{ path: newPath, anonymous: true }])
						}
					} catch (e) {
						console.log(e)
					}
					this.$emit("reload")
					this.$emit("close")
				} else {
					this.errorType = "is-danger"
					const msg = res.data?.message
					this.errors = (msg && msg !== 'ok') ? msg : 'Failed to create folder'
				}
			}).catch(err => {
				console.log(err)
				this.errorType = "is-danger"
				this.errors = err?.response?.data?.message || 'Failed to create folder'
			}).finally(() => {
				this.isloading = false
			})
		},
		// TODO refresh file list
		// reload() {
		//   this.$EventBus.$on(events.RELOAD_FILE_LIST, this.getNewList);
		// }
	},

}
</script>

<style lang="scss">
//$background: hsl(0, 0%, 97%);
//$notification-background-color: $background;
.pri-height {
	height: 5.625rem;
}
</style>
