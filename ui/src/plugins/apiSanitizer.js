/**
 * apiSanitizer.js — Second-layer Axios interceptor safety net.
 *
 * Runs AFTER normalizeApiResponse (service.js) has already shaped
 * response.data into { success, data, message }.
 *
 * Guarantees:
 *   • response.data is always a plain object (never null/undefined/primitive)
 *   • response.data.data is never undefined — null is preserved so components
 *     can distinguish "empty list" from "no response" via safeArray/safeObject
 *
 * Does NOT coerce data type (array vs object) — that is the component's
 * responsibility using $safeArray() / $safeObject().
 */
import { instance } from '@/service/service'

instance.interceptors.response.use(
    (response) => {
        if (!response.data || typeof response.data !== 'object') {
            response.data = { success: false, data: null, message: 'empty response' }
        }
        if (!('data' in response.data)) {
            response.data.data = null
        }
        return response
    },
    (error) => Promise.reject(error)
)

export default {}
