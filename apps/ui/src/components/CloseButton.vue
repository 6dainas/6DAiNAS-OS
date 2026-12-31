<script>
// The X in the corner of a dialog. A real button, so that it can be reached
// and pressed with the keyboard (#49). Registered globally in main.js.
export default {
  name: 'CloseButton',
}
</script>

<template>
  <button class="close-button" type="button" :aria-label="$t('Close')" @click="$emit('click', $event)">
    <b-icon icon="close-outline" pack="casa" />
  </button>
</template>

<style lang="scss" scoped>
.close-button {
  flex: 0 0 auto;
  padding: 0;
  border: 0;
  color: inherit;
  background: none;
}
</style>
