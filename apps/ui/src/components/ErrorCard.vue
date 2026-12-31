<script>
// Shown in place of something that could not be loaded.
export default {
  name: 'ErrorCard',
  props: {
    message: { type: String, required: true },
    loading: { type: Boolean, default: false },
  },
}
</script>

<template>
  <div class="error-card" role="alert">
    <b-icon icon="alert-circle-outline" />
    <p>{{ message }}</p>
    <b-button rounded size="is-small" type="is-dark" :loading="loading" @click="$emit('retry')">
      {{ $t('Retry') }}
    </b-button>
  </div>
</template>

<style lang="scss" scoped>
.error-card {
  display: flex;
  align-items: center;
  gap: 1rem;
  padding: 1rem 1.25rem;
  border-radius: 10px;
  text-align: left;
  color: hsl(208, 20%, 20%);
  background: #fff;

  p {
    flex: 1;
  }
}
</style>
