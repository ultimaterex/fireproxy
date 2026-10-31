export type RemoteNeighbors = { target:string; captured_at:number; source_rows:number; omitted:number; neighbors:{ address:string; count?:number; first?:number; last?:number; duration?:number; sent_bytes?:number; received_bytes?:number }[] }
const obj=(v:unknown):v is Record<string,unknown>=>!!v&&typeof v==='object'&&!Array.isArray(v)
const count=(v:unknown):v is number=>typeof v==='number'&&Number.isSafeInteger(v)&&v>=0
const number=(v:unknown):v is number=>typeof v==='number'&&Number.isFinite(v)&&v>=0&&v<=Number.MAX_SAFE_INTEGER
const time=(v:unknown):v is number=>number(v)&&v>0&&v<253402300800
// Server canonicalizes IP addresses; the UI also rejects non-address labels.
const address=(v:unknown):v is string=>typeof v==='string'&&v.length<=45&&/^[0-9a-f:.]+$/.test(v)&&(v.includes(':')||/^\d{1,3}(?:\.\d{1,3}){3}$/.test(v))
export function isRemoteNeighbors(v:unknown,target:string):v is RemoteNeighbors {
 if(!obj(v)||v.target!==target.toUpperCase()||!time(v.captured_at)||!count(v.source_rows)||!count(v.omitted)||!Array.isArray(v.neighbors)||v.neighbors.length>100||v.source_rows!==v.neighbors.length+v.omitted)return false
 if(!v.neighbors.every(r=>obj(r)&&address(r.address)&&(r.count===undefined||count(r.count))&&[r.first,r.last].every(x=>x===undefined||time(x))&&(r.duration===undefined||number(r.duration))&&(r.sent_bytes===undefined||count(r.sent_bytes))&&(r.received_bytes===undefined||count(r.received_bytes))))return false
 return new Set(v.neighbors.map(r=>r.address)).size===v.neighbors.length
}
