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
				To personalise your experience and keep you updated, please fill in a quick one-time profile. This helps us understand our community better.
			</p>

			<div class="field">
				<label class="label">Name <span class="has-text-danger">*</span></label>
				<div class="control">
					<input v-model="form.name" class="input" type="text" placeholder="Your full name" />
				</div>
				<p v-if="errors.name" class="help is-danger">{{ errors.name }}</p>
			</div>

			<div class="field">
				<label class="label">Email <span class="has-text-danger">*</span></label>
				<div class="control">
					<input v-model="form.email" class="input" type="email" placeholder="you@example.com" />
				</div>
				<p v-if="errors.email" class="help is-danger">{{ errors.email }}</p>
			</div>

			<div class="field">
				<label class="label">Profession</label>
				<div class="control">
					<input v-model="form.profession" class="input" type="text" placeholder="e.g. Software Engineer, Student…" />
				</div>
			</div>

			<div class="field mb-5">
				<label class="label">How did you find us?</label>
				<div class="control">
					<div class="select is-fullwidth">
						<select v-model="form.source">
							<option value="">Select an option</option>
							<option value="WhatsApp">WhatsApp</option>
							<option value="YouTube">YouTube</option>
							<option value="Instagram">Instagram</option>
							<option value="Facebook">Facebook</option>
							<option value="GitHub">GitHub</option>
							<option value="Friend / Word of mouth">Friend / Word of mouth</option>
							<option value="Other">Other</option>
						</select>
					</div>
				</div>
			</div>

			<button class="button is-primary is-fullwidth is-rounded" :class="{'is-loading': submitting}" @click="submit">
				Get Started →
			</button>

			<p v-if="submitError" class="has-text-danger mt-2 has-text-centered ob-err">{{ submitError }}</p>
		</div>
	</div>
</template>

<script>
export default {
	name: "onboarding-modal",
	data() {
		return {
			form: { name: "", email: "", profession: "", source: "" },
			errors: {},
			submitting: false,
			submitError: ""
		}
	},
	methods: {
		validate() {
			this.errors = {}
			if (!this.form.name.trim()) this.errors.name = "Name is required."
			if (!this.form.email.trim()) {
				this.errors.email = "Email is required."
			} else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(this.form.email)) {
				this.errors.email = "Enter a valid email address."
			}
			return Object.keys(this.errors).length === 0
		},
		async submit() {
			if (!this.validate()) return
			this.submitting = true
			this.submitError = ""
			try {
				const fd = new FormData()
				fd.append("entry.1501363626", this.form.name)
				fd.append("entry.119473930", this.form.email)
				fd.append("entry.1570676090", this.form.profession)
				fd.append("entry.902926862", this.form.source)
				await fetch(
					"https://docs.google.com/forms/d/e/1FAIpQLSfaMAaToY6U-z9TjQoFRdi7L7Mo2mnkK-e7Ka38qKyc_Blang/formResponse",
					{ method: "POST", body: fd, mode: "no-cors" }
				)
				console.log("[6DAiNAS-OS] onboarding submitted", { name: this.form.name, email: this.form.email })
			} catch (e) {
				console.warn("[6DAiNAS-OS] onboarding submit error (non-critical):", e)
			}
			localStorage.setItem("onboardingCompleted", "true")
			this.$emit("done")
			this.submitting = false
		}
	}
}
</script>

<style lang="scss" scoped>
.onboarding-overlay {
	position: fixed;
	inset: 0;
	z-index: 9999;
	background: rgba(0, 0, 0, 0.75);
	backdrop-filter: blur(8px);
}

.onboarding-card {
	background: rgba(255, 255, 255, 0.12);
	backdrop-filter: blur(20px);
	border: 1px solid rgba(255, 255, 255, 0.18);
	border-radius: 16px;
	padding: 2.5rem 3rem;
	width: 100%;
	max-width: 480px;
	color: #fff;
	box-shadow: 0 8px 32px rgba(0, 0, 0, 0.4);
}

.ob-logo {
	width: 3rem;
	height: 3rem;
	flex-shrink: 0;
}

.ob-title {
	font-size: 1.15rem;
	font-weight: 700;
	color: #fff;
	line-height: 1.3;
}

.ob-sub {
	font-size: 0.75rem;
	color: rgba(255, 255, 255, 0.65);
}

.ob-desc {
	font-size: 0.82rem;
	color: rgba(255, 255, 255, 0.75);
	line-height: 1.5;
}

.ob-err {
	font-size: 0.8rem;
}

.label {
	color: rgba(255, 255, 255, 0.85) !important;
	font-size: 0.82rem;
}

.input,
.select select {
	background: rgba(255, 255, 255, 0.15) !important;
	border-color: rgba(255, 255, 255, 0.2) !important;
	color: #fff !important;

	&::placeholder {
		color: rgba(255, 255, 255, 0.4);
	}
}

.select select option {
	background: #1a1a2e;
	color: #fff;
}

@media screen and (max-width: 480px) {
	.onboarding-card {
		margin: 1rem;
		padding: 2rem 1.5rem;
	}
}
</style>
