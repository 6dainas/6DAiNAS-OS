<template>
	<div class="create-user-page is-flex is-justify-content-center is-align-items-center">
		<div class="cu-card">
			<h2 class="cu-title mb-4">Create User</h2>

			<div class="field">
				<label class="label">Username</label>
				<div class="control">
					<input v-model="form.username" class="input" type="text" placeholder="username" />
				</div>
				<p v-if="errors.username" class="help is-danger">{{ errors.username }}</p>
			</div>

			<div class="field">
				<label class="label">Password</label>
				<div class="control">
					<input v-model="form.password" class="input" type="password" placeholder="min 6 characters" />
				</div>
				<p v-if="errors.password" class="help is-danger">{{ errors.password }}</p>
			</div>

			<div class="field mb-5">
				<label class="label">Role</label>
				<div class="control">
					<div class="select is-fullwidth">
						<select v-model="form.role">
							<option value="USER">USER</option>
							<option value="VIEWER">VIEWER</option>
							<option value="ADMIN">ADMIN</option>
						</select>
					</div>
				</div>
			</div>

			<button
				class="button is-primary is-fullwidth"
				:class="{'is-loading': submitting}"
				@click="submit"
			>
				Create User
			</button>

			<p v-if="success" class="has-text-success mt-3 has-text-centered">
				User <strong>{{ lastCreated }}</strong> created successfully.
			</p>
			<p v-if="error" class="has-text-danger mt-3 has-text-centered">{{ error }}</p>
		</div>
	</div>
</template>

<script>
import api from '@/service/api'

export default {
	name: 'create-user',
	data() {
		return {
			form: { username: '', password: '', role: 'USER' },
			errors: {},
			submitting: false,
			success: false,
			error: '',
			lastCreated: '',
		}
	},
	methods: {
		validate() {
			this.errors = {}
			if (!this.form.username.trim()) this.errors.username = 'Username is required.'
			if (!this.form.password || this.form.password.length < 6)
				this.errors.password = 'Password must be at least 6 characters.'
			return Object.keys(this.errors).length === 0
		},
		async submit() {
			if (!this.validate()) return
			this.submitting = true
			this.success = false
			this.error = ''
			try {
				await api.users.createUser({
					username: this.form.username,
					password: this.form.password,
					role: this.form.role,
				})
				this.lastCreated = this.form.username
				this.form = { username: '', password: '', role: 'USER' }
				this.success = true
			} catch (e) {
				const msg = e?.response?.data?.message
				this.error = msg || 'Failed to create user. Please try again.'
			} finally {
				this.submitting = false
			}
		},
	},
}
</script>

<style lang="scss" scoped>
.create-user-page {
	min-height: 100vh;
	background: rgba(0, 0, 0, 0.6);
}

.cu-card {
	background: rgba(255, 255, 255, 0.1);
	backdrop-filter: blur(20px);
	border: 1px solid rgba(255, 255, 255, 0.15);
	border-radius: 14px;
	padding: 2.5rem 3rem;
	width: 100%;
	max-width: 420px;
	color: #fff;
}

.cu-title {
	font-size: 1.3rem;
	font-weight: 700;
	color: #fff;
}

.label { color: rgba(255,255,255,0.85) !important; font-size: 0.85rem; }

.input,
.select select {
	background: rgba(255,255,255,0.12) !important;
	border-color: rgba(255,255,255,0.18) !important;
	color: #fff !important;
	&::placeholder { color: rgba(255,255,255,0.38); }
}

.select select option { background: #1a1a2e; color: #fff; }
</style>
