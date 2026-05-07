/**
 * runtimeGuard.js — Vue global error boundary plugin.
 *
 * Catches component-level errors that would otherwise produce a white screen.
 * Logs them for diagnostics and prevents cascade crashes.
 *
 * Install once in main.js: Vue.use(RuntimeGuardPlugin)
 */

const RuntimeGuardPlugin = {
    install(Vue) {
        const _existingHandler = Vue.config.errorHandler

        Vue.config.errorHandler = (err, vm, info) => {
            const component = vm?.$options?.name || vm?.$options?._componentTag || 'unknown'
            console.error(`[6DAiNAS RuntimeGuard] Error in <${component}> (${info}):`, err)
            if (_existingHandler) {
                try { _existingHandler(err, vm, info) } catch (_) {}
            }
        }

        Vue.config.warnHandler = (msg, vm, trace) => {
            if (process.env.NODE_ENV !== 'production') {
                console.warn('[6DAiNAS RuntimeGuard] Vue warn:', msg)
            }
        }

        Vue.prototype.$runtimeCatch = function(fn, fallback = null) {
            try {
                return fn()
            } catch (e) {
                console.error('[6DAiNAS RuntimeGuard] $runtimeCatch:', e)
                return fallback
            }
        }
    }
}

export default RuntimeGuardPlugin
