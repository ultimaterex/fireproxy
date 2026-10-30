export type BlockRecord = { device: string; destination: string; target?: string; direction?: 'in' | 'out'; count?: number }
export type BlockCapture = { begin: number; end: number; captured_at: number; omitted: number; buckets: { timestamp: number; duration: number; entries: { kind: 'block::country' | 'block::default_c'; source_records: number; omitted: number; records: BlockRecord[] }[] }[] }
const obj=(v:unknown):v is Record<string,unknown> => !!v && typeof v==='object' && !Array.isArray(v)
const count=(v:unknown):v is number => typeof v==='number' && Number.isSafeInteger(v) && v>=0
const timestamp=(v:unknown):v is number => count(v) && v>0 && v<253402300800
const record=(v:unknown):v is BlockRecord => obj(v) && typeof v.device==='string' && /^(?:[A-F0-9]{2}:){5}[A-F0-9]{2}$/.test(v.device) && typeof v.destination==='string' && /^[A-Za-z0-9:._-]{1,253}$/.test(v.destination) && (v.target===undefined || typeof v.target==='string' && /^[A-Za-z0-9_.-]{1,64}$/.test(v.target)) && (v.direction===undefined || v.direction==='in' || v.direction==='out') && (v.count===undefined || count(v.count))
export function isBlockCapture(v:unknown):v is BlockCapture {
 if(!obj(v)||!timestamp(v.begin)||!timestamp(v.end)||v.end-v.begin!==86400||!timestamp(v.captured_at)||!count(v.omitted)||!Array.isArray(v.buckets)||v.buckets.length>32)return false
 let total=0
 for(const b of v.buckets){if(!obj(b)||!timestamp(b.timestamp)||b.timestamp<v.begin||b.timestamp>=v.end||!count(b.duration)||b.duration===0||b.duration>31536000||!Array.isArray(b.entries)||b.entries.length>2)return false
  if(new Set(b.entries.map(e=>obj(e)?e.kind:null)).size!==b.entries.length)return false
  for(const e of b.entries){if(!obj(e)||!['block::country','block::default_c'].includes(String(e.kind))||!count(e.source_records)||!count(e.omitted)||!Array.isArray(e.records)||e.records.length>400||e.records.length+e.omitted!==e.source_records||!e.records.every(record))return false;total+=e.records.length}
 }
 return total<=1000 && new Set(v.buckets.map(b=>b.timestamp)).size===v.buckets.length
}
