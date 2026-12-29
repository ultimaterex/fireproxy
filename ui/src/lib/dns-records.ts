export type DNSRecord = { id: string; domain: string; answer?: string; answer_withheld?: boolean; notes?: string; action: string; type: string; exact_match?: boolean; scopes: {kind: string; id: string}[]; scope_known?: boolean; revision: string; writable: boolean }
export type DNSRecordsView = { records: DNSRecord[]; omitted?: number }
export type DNSRecordDraft = { domain: string; answer: string; notes: string }
export type DNSRecordsPatch = { id: string; revision: string; domain?: string; answer?: string; answer_withheld?: boolean; notes?: string }
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value)
export function isDNSRecord(value: unknown): value is DNSRecord {
 if (!object(value) || !['id','domain','action','type','revision'].every(key => typeof value[key] === 'string') || !(value.id as string).trim() || !(value.revision as string).trim() || typeof value.writable !== 'boolean' || !Array.isArray(value.scopes)) return false
 if (!['answer','notes'].every(key => value[key] === undefined || typeof value[key] === 'string') || !['answer_withheld','exact_match','scope_known'].every(key => value[key] === undefined || typeof value[key] === 'boolean')) return false
 return value.scopes.every(scope => object(scope) && typeof scope.kind === 'string' && typeof scope.id === 'string')
}
export function isDNSRecordsView(value: unknown): value is DNSRecordsView {
 if (!object(value) || !Array.isArray(value.records) || value.omitted !== undefined && (!Number.isSafeInteger(value.omitted) || (value.omitted as number) < 0)) return false
 const ids = new Set<string>()
 return value.records.every(row => { if (!isDNSRecord(row) || ids.has(row.id)) return false; ids.add(row.id); return true })
}
function ipKey(value: string): string {
 const text = value.trim()
 if (!isDNSLiteralIP(text)) return ''
 return new URL(`http://[${text.includes(':') ? text : `::ffff:${text}`}]/`).hostname
}
export function dnsRecordConfirmed(before: DNSRecord, after: DNSRecord, patch: DNSRecordsPatch): boolean {
 const scopes = (row: DNSRecord) => row.scopes.map(scope => JSON.stringify([scope.kind,scope.id])).sort().join('|')
 return after.id === before.id && after.action === before.action && after.type === before.type && after.exact_match === before.exact_match && after.scope_known === before.scope_known && scopes(after) === scopes(before)
  && after.domain === (patch.domain === undefined ? before.domain : patch.domain.trim().toLowerCase())
  && (patch.answer === undefined ? after.answer === before.answer : !!after.answer && ipKey(after.answer) !== '' && ipKey(after.answer) === ipKey(patch.answer))
  && (after.notes ?? '') === (patch.notes ?? before.notes ?? '')
}

export function initialDNSRecordDraft(record: DNSRecord): DNSRecordDraft { return {domain: record.domain, answer: record.answer ?? '', notes: record.notes ?? ''} }
export function isDNSLiteralIP(value: string) {
 const text = value.trim()
 if (/^\d+\.\d+\.\d+\.\d+$/.test(text)) return text.split('.').every(part => /^(0|[1-9]\d{0,2})$/.test(part) && Number(part) <= 255)
 if (!text.includes(':') || !/^[0-9a-fA-F:.]+$/.test(text)) return false
 try { return new URL(`http://[${text}]/`).hostname.startsWith('[') } catch { return false }
}
export function dnsRecordChanges(record: DNSRecord, draft: DNSRecordDraft) {
 const original = initialDNSRecordDraft(record)
 const patch: DNSRecordsPatch = {id:record.id,revision:record.revision}
 const rows: {label: string; before: string; after: string}[] = []
 for (const key of ['domain','answer','notes'] as const) { if (draft[key] !== original[key]) { patch[key] = draft[key];rows.push({label:{domain:'Domain / pattern',answer:record.action === 'resolve' ? 'Upstream resolver IP' : 'Literal IP answer',notes:'Notes'}[key],before:original[key] || 'None',after:draft[key] || 'None'}) } }
 const domain = draft.domain.trim().toLowerCase().replace(/^\*\./, '')
 const domainValid = domain.length > 0 && domain.length <= 253 && !isDNSLiteralIP(domain) && domain.split('.').every(label => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label))
 const errors = {
  domain: domainValid ? undefined : 'Enter an ASCII domain or a leading *. wildcard.',
  answer: isDNSLiteralIP(draft.answer) ? undefined : 'Enter one literal IPv4 or IPv6 address.',
  notes: new TextEncoder().encode(draft.notes).length <= 200 && !draft.notes.includes('\0') && !draft.notes.includes('\r') ? undefined : 'Use up to 200 UTF-8 bytes without NUL or carriage return.',
 }
 return {patch,rows,changed:rows.length>0,errors,valid:!Object.values(errors).some(Boolean)}
}
