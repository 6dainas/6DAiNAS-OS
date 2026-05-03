<template>
	<div class="onboarding-overlay is-flex is-justify-content-center is-align-items-center">
		<div class="onboarding-card">
			<div class="onboarding-header is-flex is-align-items-center mb-4">
				<img alt="6DAiNAS-OS" src="../assets/img/logo/logo.svg" class="ob-logo mr-3" />
				<div>
					<div class="ob-title">Welcome to 6DAiNAS-OS</div>
					<div class="ob-sub">India's 1st Open Source AI NAS OS</div>
				</div>
			</div>

			<p class="ob-desc mb-4">
				Help us improve your experience — please fill in this one-time profile. Takes less than 60 seconds.
			</p>

			<!-- Name -->
			<div class="field">
				<label class="label">Name <span class="has-text-danger">*</span></label>
				<div class="control">
					<input v-model="form.name" class="input" type="text" placeholder="Your full name" />
				</div>
				<p v-if="errors.name" class="help is-danger">{{ errors.name }}</p>
			</div>

			<!-- Email -->
			<div class="field">
				<label class="label">Email <span class="has-text-danger">*</span></label>
				<div class="control">
					<input v-model="form.email" class="input" type="email" placeholder="you@example.com" />
				</div>
				<p v-if="errors.email" class="help is-danger">{{ errors.email }}</p>
			</div>

			<!-- Profession (multi-select checkboxes) -->
			<div class="field">
				<label class="label">Profession</label>
				<div class="ob-checkbox-grid">
					<label v-for="opt in professionOptions" :key="opt" class="ob-checkbox">
						<input type="checkbox" :value="opt" v-model="form.profession" />
						<span>{{ opt }}</span>
					</label>
				</div>
			</div>

			<!-- Experience -->
			<div class="field">
				<label class="label">Experience with NAS / Servers</label>
				<div class="control">
					<div class="select is-fullwidth">
						<select v-model="form.experience">
							<option value="">Select experience level</option>
							<option value="Beginner (never used one)">Beginner (never used one)</option>
							<option value="Intermediate (used once or twice)">Intermediate (used once or twice)</option>
							<option value="Advanced (use regularly)">Advanced (use regularly)</option>
							<option value="Expert (professional / homelab)">Expert (professional / homelab)</option>
						</select>
					</div>
				</div>
			</div>

			<!-- Source (how did you find us) -->
			<div class="field">
				<label class="label">How did you find 6DAiNAS-OS?</label>
				<div class="control">
					<div class="select is-fullwidth">
						<select v-model="form.source">
							<option value="">Select an option</option>
							<option value="YouTube">YouTube</option>
							<option value="Instagram">Instagram</option>
							<option value="GitHub">GitHub</option>
							<option value="Friend">Friend</option>
							<option value="Other">Other</option>
						</select>
					</div>
				</div>
			</div>

			<!-- Usage (multi-select) -->
			<div class="field">
				<label class="label">What will you use it for?</label>
				<div class="ob-checkbox-grid">
					<label v-for="opt in usageOptions" :key="opt" class="ob-checkbox">
						<input type="checkbox" :value="opt" v-model="form.usage" />
						<span>{{ opt }}</span>
					</label>
				</div>
			</div>

			<!-- Payment willingness -->
			<div class="field">
				<label class="label">Would you pay for premium features?</label>
				<div class="control">
					<div class="select is-fullwidth">
						<select v-model="form.payment">
							<option value="">Select an option</option>
							<option value="Yes, definitely">Yes, definitely</option>
							<option value="Maybe, depends on price">Maybe, depends on price</option>
							<option value="No, I prefer free only">No, I prefer free only</option>
							<option value="Not sure yet">Not sure yet</option>
						</select>
					</div>
				</div>
			</div>

			<!-- Feature request (free text) -->
			<div class="field mb-5">
				<label class="label">What feature do you want most?</label>
				<div class="control">
					<input v-model="form.feature" class="input" type="text" placeholder="e.g. AI media sorting, remote access…" />
				</div>
			</div>

			<button
				class="button is-primary is-fullwidth is-rounded"
				:class="{'is-loading': submitting}"
				@click="submit"
			>
				Get Started →
			</button>

			<p v-if="submitError" class="has-text-danger mt-2 has-text-centered ob-err">{{ submitError }}</p>
		</div>
	</div>
</template>

<script>
import api from '@/service/api'

const GOOGLE_FORM_URL =
	'https://docs.google.com/forms/d/e/1FAIpQLSfaMAaToY6U-z9TjQoFRdi7L7Mo2mnkK-e7Ka38qKyc_Blang/formResponse'

export default {
	name: 'onboarding-modal',
	data() {
		return {
			form: {
				name: '',
				email: '',
				profession: [],   // multi-select → array
				experience: '',
				source: '',
				usage: [],        // multi-select → array
				payment: '',
				feature: '',
			},
			errors: {},
			submitting: false,
			submitError: '',
			professionOptions: [
				'Software Engineer',
				'DevOps / SysAdmin',
				'Data Scientist / ML Engineer',
				'Student',
				'Entrepreneur / Startup',
				'Content Creator',
				'Homelab Enthusiast',
				'Other',
			],
			usageOptions: [
				'Media Server (Plex / Jellyfin)',
				'Personal Cloud Storage',
				'Home Automation',
				'AI / ML Workloads',
				'Surveillance / CCTV',
				'Game Server',
				'Business / Work Files',
				'Learning / Experiments',
			],
		}
	},
	methods: {
		validate() {
			this.errors = {}
			if (!this.form.name.trim()) this.errors.name = 'Name is required.'
			if (!this.form.email.trim()) {
				this.errors.email = 'Email is required.'
			} else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(this.form.email)) {
				this.errors.email = 'Enter a valid email address.'
			}
			return Object.keys(this.errors).length === 0
		},

		async submitToGoogleForm() {
			try {
				const fd = new FormData()
				fd.append('entry.1501363626', this.form.name)
				fd.append('entry.119473930', this.form.email)
				fd.append('entry.1570676090', this.form.profession.join(', '))
				fd.append('entry.1813589199', this.form.experience)
				fd.append('entry.902926862', this.form.source)
				fd.append('entry.808437968', this.form.usage.join(', '))
				fd.append('entry.676149606', this.form.payment)
				fd.append('entry.477501662', this.form.feature)
				await fetch(GOOGLE_FORM_URL, { method: 'POST', body: fd, mode: 'no-cors' })
			} catch (e) {
				console.warn('[6DAiNAS-OS] Google Form submit (non-critical):', e)
			}
		},

		async submitToBackend() {
			try {
				await api.users.onboarding({
					name:       this.form.name,
					email:      this.form.email,
					profession: this.form.profession.join(', '),
					experience: this.form.experience,
					source:     this.form.source,
					usage:      this.form.usage.join(', '),
					payment:    this.form.payment,
					feature:    this.form.feature,
				})
			} catch (e) {
				console.warn('[6DAiNAS-OS] Backend onboarding save (non-critical):', e)
			}
		},

		async submit() {
			if (!this.validate()) return
			this.submitting = true
			this.submitError = ''
			try {
				// Fire both in parallel — Google Form failure must never block the user
				await Promise.allSettled([
					this.submitToGoogleForm(),
					this.submitToBackend(),
				])
				localStorage.setItem('onboardingCompleted', 'true')
				this.$store.commit('SET_ONBOARDING_COMPLETED', true)
				this.$emit('done')
			} catch (e) {
				this.submitError = 'Something went wrong. Please try again.'
				console.error('[6DAiNAS-OS] onboarding error:', e)
			} finally {
				this.submitting = false
			}
		},
	},
}
</script>

<style lang="scss" scoped>
.onboarding-overlay {
	position: fixed;
	inset: 0;
	z-index: 9999;
	background: rgba(0, 0, 0, 0.82);
	backdrop-filter: blur(10px);
	overflow-y: auto;
	padding: 2rem 1rem;
	align-items: flex-start !important;
}

.onboarding-card {
	background: rgba(255, 255, 255, 0.11);
	backdrop-filter: blur(24px);
	border: 1px solid rgba(255, 255, 255, 0.16);
	border-radius: 16px;
	padding: 2.5rem 3rem;
	width: 100%;
	max-width: 540px;
	color: #fff;
	box-shadow: 0 8px 40px rgba(0, 0, 0, 0.5);
	margin: auto;
}

.ob-logo { width: 3rem; height: 3rem; flex-shrink: 0; }
.ob-title { font-size: 1.15rem; font-weight: 700; color: #fff; line-height: 1.3; }
.ob-sub   { font-size: 0.75rem; color: rgba(255,255,255,0.6); }
.ob-desc  { font-size: 0.82rem; color: rgba(255,255,255,0.72); line-height: 1.5; }
.ob-err   { font-size: 0.8rem; }

.label {
	color: rgba(255,255,255,0.85) !important;
	font-size: 0.82rem;
}

.input,
.select select {
	background: rgba(255,255,255,0.13) !important;
	border-color: rgba(255,255,255,0.18) !important;
	color: #fff !important;
	&::placeholder { color: rgba(255,255,255,0.38); }
}

.select select option { background: #1a1a2e; color: #fff; }

.ob-checkbox-grid {
	display: grid;
	grid-template-columns: 1fr 1fr;
	gap: 0.4rem 1rem;
}

.ob-checkbox {
	display: flex;
	align-items: center;
	gap: 0.4rem;
	cursor: pointer;
	font-size: 0.8rem;
	color: rgba(255,255,255,0.82);

	input[type='checkbox'] {
		accent-color: #7c3aed;
		width: 1rem;
		height: 1rem;
		flex-shrink: 0;
	}
}

@media screen and (max-width: 480px) {
	.onboarding-card { padding: 2rem 1.5rem; }
	.ob-checkbox-grid { grid-template-columns: 1fr; }
}
</style>
