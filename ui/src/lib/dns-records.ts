export type DNSRecord = { id: string; domain: string; answer?: string; answer_withheld?: boolean; notes?: string; action: string; type: string; exact_match?: boolean; scopes: {kind: string; id: string}[]; scope_known?: boolean; revision: string; writable: boolean }
export type DNSRecordsView = { records: DNSRecord[]; omitted?: number }
export type DNSRecordDraft = { domain: string; answer: string; notes: string }
export type DNSRecordsPatch = { id: string; revision: string; domain?: string; answer?: string; answer_withheld?: boolean; notes?: string }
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
