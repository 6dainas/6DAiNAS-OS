<!--
 * @Author: Jerryk jerry@icewhale.org
 * @Date: 2022-05-30 20:15:05
 * @LastEditors: Jerryk jerry@icewhale.org
 * @LastEditTime: 2022-07-14 12:13:15
 * @FilePath: \CasaOS-UI\src\components\filebrowser\components\OperationStatusBar.vue
 * @Description: 
 * 
 * Copyright (c) 2022 by IceWhale, All Rights Reserved. 
-->
<template>
	<div v-if="isShow" class="mr-2 operation-status-bar">
		<popper :options="{
			placement: 'top',
			modifiers: { offset: { offset: '0,5px' } }
		}" enter-active-class="animated fadeIn" leave-active-class=" fadeOut" trigger="clickToOpen">
			<div class="popper">
				<div class="is-flex is-align-items-center">
					<div class=" is-flex-grow-1">
						<p class="card-header-title mb-0">{{ $t('Current Tasks') }}</p>
					</div>
					<div class=" is-flex-shrink-0 mr-2">
						<b-button :label="$t('cancel-all')" :loading="isLoading" class="mr-2" rounded size="is-small"
								  type="is-primary is-light" @click="cancel"/>
					</div>
				</div>

				<operation-status-item v-for="task in taskList" :key="task.id" :data="task"></operation-status-item>
			</div>
			<b-button slot="reference" rounded size="is-small" type="is-primary is-light">
				<b-icon custom-class="mdi-spin" custom-size=" mdi-18px" icon="autorenew"></b-icon>
			</b-button>
		</popper>
	</div>
</template>

<script>
import Popper              from 'vue-popperjs';

import 'vue-popperjs/dist/vue-popper.css';
import OperationStatusItem from './OperationStatusItem.vue';

export default {
	name: "operation-status-bar",
	components: {
		Popper,
		OperationStatusItem,
	},
	data() {
		return {
			taskList: [],
			isLoading: false
		}
	},
	computed: {
		isShow() {
			return this.taskList.length > 0
		}
	},
	methods: {
		cancel() {
			this.isLoading = true
			this.$api.batch.deleteTask(0).then(res => {
				if (res.data.success !== 0) {
					this.$buefy.toast.open({ message: res.data.message || 'Delete failed', type: 'is-danger' })
				}
			}).catch(err => {
				this.$buefy.toast.open({ message: err?.response?.data?.message || 'Delete failed', type: 'is-danger' })
			}).finally(() => {
				this.isLoading = false
			})
		}
	},
	sockets: {
		"6dainas:file:operate"(res) {
			const raw = res?.Properties?.file_operate
			if (!raw) return
			try {
				const { data: taskList = [] } = JSON.parse(raw)
				this.taskList = taskList.filter(task => !task.finished)
			} catch (_) { /* malformed payload — ignore */ }
		}
	}
}
</script>

<style>

</style>