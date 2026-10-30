export type DeviceUsage = { target: string; begin?: number; end?: number; upload?: number; download?: number; captured_at: number; points: { timestamp: number; upload?: number; download?: number }[] }
const obj = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)
const number = (v: unknown) => typeof v === 'number' && Number.isFinite(v) && v >= 0 && v <= Number.MAX_SAFE_INTEGER
const time = (v: unknown) => number(v) && Number.isSafeInteger(v) && (v as number) > 0 && (v as number) < 253402300800
export function isDeviceUsage(v: unknown, target: string): v is DeviceUsage {
 if (!obj(v) || v.target !== target.toUpperCase() || !time(v.captured_at) || ![v.begin,v.end].every(x => x === undefined || time(x)) || typeof v.begin === 'number' && typeof v.end === 'number' && v.end <= v.begin || ![v.upload,v.download].every(x => x === undefined || number(x)) || !Array.isArray(v.points) || v.points.length > 128) return false
 if (!v.points.every(p => obj(p) && time(p.timestamp) && [p.upload,p.download].every(x => x === undefined || number(x)))) return false
 return new Set(v.points.map(p => p.timestamp)).size === v.points.length
}
