export type DeviceAppUsage = { target: string; begin: number; end: number; captured_at: number; omitted: number; apps: { id: string; category?: string; total_minutes?: number; unique_minutes?: number }[] }
const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)
const count = (v: unknown) => typeof v === 'number' && Number.isSafeInteger(v) && v >= 0
const number = (v: unknown) => typeof v === 'number' && Number.isFinite(v) && v >= 0 && v <= Number.MAX_SAFE_INTEGER
const id = (v: unknown) => typeof v === 'string' && /^[A-Za-z0-9_.-]{1,64}$/.test(v)
export function isDeviceAppUsage(v: unknown, target: string): v is DeviceAppUsage {
 if (!object(v) || v.target !== target.toUpperCase() || !count(v.begin) || !count(v.end) || Number(v.begin) <= 0 || Number(v.end) >= 253402300800 || Number(v.end) - Number(v.begin) !== 3600 || !count(v.captured_at) || Number(v.captured_at) <= 0 || Number(v.captured_at) >= 253402300800 || !count(v.omitted) || !Array.isArray(v.apps) || v.apps.length > 64) return false
 if (!v.apps.every(a => object(a) && id(a.id) && (a.category === undefined || id(a.category)) && (a.total_minutes === undefined || number(a.total_minutes)) && (a.unique_minutes === undefined || count(a.unique_minutes)) && (a.total_minutes !== undefined || a.unique_minutes !== undefined))) return false
 return new Set(v.apps.map(a => a.id)).size === v.apps.length
}
