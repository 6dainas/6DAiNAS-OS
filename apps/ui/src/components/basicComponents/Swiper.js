// Vue 2 carousel components around Swiper, replacing vue-awesome-swiper 4,
// which only supports Swiper 5 (GHSA-p3hc-fv2j-rp68 and GHSA-hmx5-qpq5-p643,
// prototype pollution, fixed in Swiper 12.1.2). They keep vue-awesome-swiper's
// API as the app used it:
// - <Swiper :options>: the Swiper options; Navigation, Pagination and Autoplay
//   are always available.
// - `ready` (with the Swiper instance) and every Swiper event, also under its
//   kebab-case name (e.g. `observer-update`), with Swiper's arguments.
// - `vm.$swiper`: the Swiper instance (not reactive).
// - Slots: default (the slides), `pagination`, `button-prev`, `button-next`.
// - <SwiperSlide>: one slide; Swiper re-measures when slides change.
// The root element has both `swiper` (Swiper 7+) and `swiper-container`
// (the class the app's styles were written for).
import SwiperClass from 'swiper'
import { Autoplay, Navigation, Pagination } from 'swiper/modules'
// Swiper's CSS is imported globally in main.js.

const MODULES = [Navigation, Pagination, Autoplay]

const kebabCase = name => name.replace(/([a-z])([A-Z])/g, '$1-$2').toLowerCase()

export const Swiper = {
  name: 'Swiper',
  props: {
    options: {
      type: Object,
      default: () => ({}),
    },
  },
  mounted() {
    this.initSwiper()
  },
  activated() {
    this.updateSwiper()
  },
  updated() {
    this.updateSwiper()
  },
  beforeDestroy() {
    if (this.$swiper && !this.$swiper.destroyed)
      this.$swiper.destroy(true, true)
    this.$swiper = null
  },
  methods: {
    initSwiper() {
      const swiper = new SwiperClass(this.$el, { ...this.options, modules: MODULES })
      this.$swiper = swiper
      swiper.onAny((event, ...args) => {
        this.$emit(event, ...args)
        const kebab = kebabCase(event)
        if (kebab !== event)
          this.$emit(kebab, ...args)
      })
      this.$emit('ready', swiper)
    },
    updateSwiper() {
      const swiper = this.$swiper
      if (!swiper || swiper.destroyed)
        return
      swiper.update()
      swiper.navigation?.update()
      if (swiper.pagination && swiper.pagination.el) {
        swiper.pagination.render()
        swiper.pagination.update()
      }
    },
  },
  render(h) {
    return h('div', { staticClass: 'swiper swiper-container' }, [
      h('div', { staticClass: 'swiper-wrapper' }, this.$slots.default),
      this.$slots.pagination,
      this.$slots['button-prev'],
      this.$slots['button-next'],
    ])
  },
}

export const SwiperSlide = {
  name: 'SwiperSlide',
  mounted() {
    this.update()
  },
  updated() {
    this.update()
  },
  methods: {
    update() {
      const swiper = this.$parent?.$swiper
      if (swiper && !swiper.destroyed)
        swiper.update()
    },
  },
  render(h) {
    return h('div', { staticClass: 'swiper-slide' }, this.$slots.default)
  },
}
