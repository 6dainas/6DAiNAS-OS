<template>
  <!-- Sprint.32 — Degraded-mode runtime status banner.
       Renders ONLY when one or more services are degraded/failed.
       Never blocks onboarding or dashboard load — it's an overlay banner.
       Auto-dismisses when all services recover.
  -->
  <transition name="rs-slide">
    <div v-if="visible" class="runtime-status-banner" :class="bannerClass" role="alert">
      <div class="rs-inner is-flex is-align-items-center">

        <!-- Icon -->
        <span class="rs-icon mr-3">
          <b-icon :icon="bannerIcon" size="is-small"></b-icon>
        </span>

        <!-- Message -->
        <div class="rs-body is-flex-grow-1">
          <span class="rs-lead">{{ bannerTitle }}</span>
          <span class="rs-services ml-1" v-if="criticalNames.length">
            {{ criticalNames.join(', ') }}
          </span>
          <span class="rs-sub ml-2" v-if="degradedNames.length && !criticalNames.length">
            {{ degradedNames.join(', ') }} degraded
          </span>
        </div>

        <!-- Detail toggle -->
        <button v-if="hasServices" class="rs-detail-btn mr-2" @click="showDetail = !showDetail">
          {{ showDetail ? 'Hide' : 'Details' }}
        </button>

        <!-- Dismiss -->
        <button class="rs-close" @click="dismiss" aria-label="Dismiss">×</button>
      </div>

      <!-- Expandable service list -->
      <transition name="rs-expand">
        <ul v-if="showDetail && hasServices" class="rs-list">
          <li v-for="svc in services" :key="svc.name" class="rs-item">
            <span class="rs-dot" :class="svc.critical ? 'is-danger' : 'is-warning'"></span>
            <span class="rs-svc-name">{{ svc.name }}</span>
            <span class="rs-state ml-1">({{ svc.active_state }})</span>
            <span v-if="svc.restart_count > 0" class="rs-restarts ml-1">
              ↺ {{ svc.restart_count }}
            </span>
            <span class="rs-triage ml-2">— {{ svc.triage }}</span>
          </li>
        </ul>
      </transition>
    </div>
  </transition>
</template>

<script>
import { useDegradedMode } from '@/composables/useDegradedMode'

export default {
  name: 'runtime-status',

  data() {
    return {
      dismissed: false,
      showDetail: false,
      // Track last overallHealth when dismissed so we re-show on new failures
      dismissedHealth: null,
    }
  },

  computed: {
    _degraded() {
      return useDegradedMode()
    },
    services() {
      return Array.isArray(this._degraded.services) ? this._degraded.services : []
    },
    overallHealth() {
      return this._degraded.overallHealth || 'healthy'
    },
    hasServices() {
      return this.services.length > 0
    },
    criticalNames() {
      return this.services.filter(s => s.critical).map(s => s.name)
    },
    degradedNames() {
      return this.services.filter(s => !s.critical).map(s => s.name)
    },
    isCritical() {
      return this.overallHealth === 'critical'
    },
    bannerClass() {
      return this.isCritical ? 'is-critical' : 'is-degraded'
    },
    bannerIcon() {
      return this.isCritical ? 'alert-circle' : 'alert'
    },
    bannerTitle() {
      if (this.isCritical) return 'Critical service failure:'
      return 'Service degraded:'
    },
    visible() {
      if (!this.hasServices) return false
      // Re-show if health state changed since we dismissed
      if (this.dismissed && this.dismissedHealth === this.overallHealth) return false
      if (this.dismissed) {
        this.dismissed = false  // reset dismiss when state changes
      }
      return true
    },
  },

  methods: {
    dismiss() {
      this.dismissed = true
      this.dismissedHealth = this.overallHealth
      this.showDetail = false
    },
  },
}
</script>

<style lang="scss" scoped>
.runtime-status-banner {
  position: fixed;
  bottom: 1rem;
  left: 50%;
  transform: translateX(-50%);
  z-index: 8888;
  min-width: 320px;
  max-width: 700px;
  width: calc(100vw - 2rem);
  border-radius: 10px;
  padding: 0.65rem 1rem;
  font-size: 0.82rem;
  backdrop-filter: blur(12px);
  box-shadow: 0 4px 24px rgba(0,0,0,0.35);

  &.is-critical {
    background: rgba(220, 38, 38, 0.88);
    border: 1px solid rgba(255, 100, 100, 0.4);
    color: #fff;
  }
  &.is-degraded {
    background: rgba(217, 119, 6, 0.88);
    border: 1px solid rgba(255, 200, 50, 0.4);
    color: #fff;
  }
}

.rs-inner {
  gap: 0.4rem;
}

.rs-icon { opacity: 0.9; flex-shrink: 0; }

.rs-lead { font-weight: 600; }
.rs-services { font-weight: 700; }
.rs-sub  { opacity: 0.85; }

.rs-detail-btn {
  background: rgba(255,255,255,0.2);
  border: 1px solid rgba(255,255,255,0.35);
  border-radius: 4px;
  color: #fff;
  font-size: 0.75rem;
  padding: 0.15rem 0.5rem;
  cursor: pointer;
  flex-shrink: 0;
  &:hover { background: rgba(255,255,255,0.3); }
}

.rs-close {
  background: transparent;
  border: none;
  color: rgba(255,255,255,0.85);
  font-size: 1.1rem;
  line-height: 1;
  cursor: pointer;
  flex-shrink: 0;
  padding: 0 0.2rem;
  &:hover { color: #fff; }
}

.rs-list {
  list-style: none;
  margin: 0.5rem 0 0 0;
  padding: 0;
  border-top: 1px solid rgba(255,255,255,0.2);
  padding-top: 0.4rem;
}

.rs-item {
  padding: 0.2rem 0;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.15rem;
}

.rs-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  flex-shrink: 0;
  &.is-danger  { background: #ff4d4d; }
  &.is-warning { background: #ffd700; }
}

.rs-svc-name { font-weight: 600; }
.rs-state    { opacity: 0.75; font-size: 0.76rem; }
.rs-restarts { opacity: 0.85; font-size: 0.76rem; }
.rs-triage   { opacity: 0.85; font-size: 0.76rem; font-style: italic; }

// Transitions
.rs-slide-enter-active,
.rs-slide-leave-active { transition: all 0.3s ease; }
.rs-slide-enter,
.rs-slide-leave-to     { transform: translateX(-50%) translateY(2rem); opacity: 0; }

.rs-expand-enter-active,
.rs-expand-leave-active { transition: max-height 0.25s ease, opacity 0.2s ease; max-height: 300px; }
.rs-expand-enter,
.rs-expand-leave-to     { max-height: 0; opacity: 0; }
</style>
