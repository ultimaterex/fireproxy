export type LinkedDomains = { target: string; domains: string[]; source_rows: number; omitted: number; captured_at: number }
const obj=(v:unknown):v is Record<string,unknown> => !!v && typeof v==='object' && !Array.isArray(v)
const count=(v:unknown):v is number => typeof v==='number' && Number.isSafeInteger(v) && v>=0
export function plausibleIP(v:string):boolean {
 if(v.includes(':'))return /^[0-9A-Fa-f:]+$/.test(v)
 const parts=v.split('.');return parts.length===4 && parts.every(p=>/^\d{1,3}$/.test(p)&&Number(p)<=255)
}
export function isLinkedDomains(v:unknown,target:string):v is LinkedDomains {
 if(!obj(v)||v.target!==target||!count(v.source_rows)||!count(v.omitted)||!count(v.captured_at)||v.captured_at<=0||v.captured_at>=253402300800||!Array.isArray(v.domains)||v.domains.length>100||v.source_rows!==v.domains.length+v.omitted)return false
 return v.domains.every(d=>typeof d==='string' && d.length<=253 && /^[a-z0-9.-]+$/.test(d) && d.includes('.')) && new Set(v.domains).size===v.domains.length
}
