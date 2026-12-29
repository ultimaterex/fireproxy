export type DeviceNeighbors = { target: string; captured_at: number; source_rows: number; omitted: number; neighbors: { mac: string; count?: number; first?: number; last?: number; duration?: number; sent_bytes?: number; received_bytes?: number }[] }
const obj=(v:unknown):v is Record<string,unknown> => !!v && typeof v==='object' && !Array.isArray(v)
const count=(v:unknown):v is number => typeof v==='number' && Number.isSafeInteger(v) && v>=0
const number=(v:unknown):v is number => typeof v==='number' && Number.isFinite(v) && v>=0 && v<=Number.MAX_SAFE_INTEGER
const time=(v:unknown):v is number => number(v) && v>0 && v<253402300800
export function isDeviceNeighbors(v:unknown,target:string):v is DeviceNeighbors {
 if(!obj(v)||v.target!==target.toUpperCase()||!count(v.captured_at)||!time(v.captured_at)||!count(v.source_rows)||!count(v.omitted)||!Array.isArray(v.neighbors)||v.neighbors.length>100||v.source_rows!==v.neighbors.length+v.omitted)return false
 if(!v.neighbors.every(r=>obj(r)&&typeof r.mac==='string'&&/^(?:[A-F0-9]{2}:){5}[A-F0-9]{2}$/.test(r.mac)&&(r.count===undefined||count(r.count))&&[r.first,r.last].every(x=>x===undefined||time(x))&&(r.duration===undefined||number(r.duration))&&(r.sent_bytes===undefined||count(r.sent_bytes))&&(r.received_bytes===undefined||count(r.received_bytes))))return false
 return new Set(v.neighbors.map(r=>r.mac)).size===v.neighbors.length
}
