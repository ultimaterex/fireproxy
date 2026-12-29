import { describe, expect, it } from 'vitest'
import { dnsRecordChanges, initialDNSRecordDraft, isDNSLiteralIP, isDNSRecord, isDNSRecordsView, dnsRecordConfirmed, type DNSRecord } from './dns-records'

const record: DNSRecord = { id: '42', domain: 'old.example.test', answer: '192.0.2.10', action: 'address', type: 'dns', scopes: [], revision: 'a'.repeat(64), writable: true }
describe('custom DNS record drafts', () => {
  it('identifies the invalid field without marking valid sibling values invalid', () => {
    const change = dnsRecordChanges(record, { ...initialDNSRecordDraft(record), answer: 'https://resolver.invalid' })
    expect(change.valid).toBe(false)
    expect(change.errors.answer).toContain('literal IPv4 or IPv6')
    expect(change.errors.domain).toBeUndefined()
    expect(change.errors.notes).toBeUndefined()
    expect(dnsRecordChanges(record, { ...initialDNSRecordDraft(record), notes: 'é'.repeat(101) }).errors.notes).toContain('UTF-8 bytes')
  })
  it('submits only changed fields and retains untouched scope and matching settings', () => {
    const draft = { ...initialDNSRecordDraft(record), answer: '2001:db8::1' }
    const change = dnsRecordChanges(record, draft)
    expect(change.valid).toBe(true)
    expect(change.patch).toEqual({ id: '42', revision: record.revision, answer: '2001:db8::1' })
    expect(dnsRecordChanges(record, initialDNSRecordDraft(record)).changed).toBe(false)
  })
  it('distinguishes domains and leading wildcard patterns from IP addresses and URLs', () => {
    for (const domain of ['*.example.test', 'EXAMPLE.test', 'host']) expect(dnsRecordChanges(record, { ...initialDNSRecordDraft(record), domain }).valid).toBe(true)
    for (const domain of ['192.0.2.1', 'https://example.test', 'bad..test', 'a*.test', '*.192.0.2.1']) expect(dnsRecordChanges(record, { ...initialDNSRecordDraft(record), domain }).valid).toBe(false)
    for (const address of ['192.0.2.1', '2001:db8::1', '::ffff:192.0.2.1']) expect(isDNSLiteralIP(address)).toBe(true)
    for (const address of ['01.2.3.4', '192.0.2.999', 'example.test', 'fe80::1%eth0', '1.2.3.4,1.2.3.5']) expect(isDNSLiteralIP(address)).toBe(false)
  })
  it('validates notes by UTF-8 bytes rather than characters', () => {
    expect(dnsRecordChanges(record, { ...initialDNSRecordDraft(record), notes: 'é'.repeat(100) }).valid).toBe(true)
    expect(dnsRecordChanges(record, { ...initialDNSRecordDraft(record), notes: 'é'.repeat(101) }).valid).toBe(false)
    expect(dnsRecordChanges(record, { ...initialDNSRecordDraft(record), notes: 'bad\rnote' }).valid).toBe(false)
  })
})

it('labels resolver changes separately and never submits action or scope',()=>{
 const resolver={...record,action:'resolve'}
 const change=dnsRecordChanges(resolver,{...initialDNSRecordDraft(resolver),answer:'2001:db8::53'})
 expect(change.valid).toBe(true)
 expect(change.rows[0]?.label).toBe('Upstream resolver IP')
 expect(change.patch).toEqual({id:'42',revision:record.revision,answer:'2001:db8::53'})
 for(const answer of ['192.0.2.53#5353','dns.example.test','https://dns.example.test/dns-query'])expect(dnsRecordChanges(resolver,{...initialDNSRecordDraft(resolver),answer}).valid).toBe(false)
})


describe('DNS observation identity and confirmation',()=>{
 it('validates source shape, unique IDs and scopes before changing the selected record',()=>{
  expect(isDNSRecord(record)).toBe(true)
  expect(isDNSRecordsView({records:[record]})).toBe(true)
  for(const value of [null,{}, {...record,scopes:null},{...record,notes:{}},{...record,writable:'true'}]) expect(isDNSRecord(value)).toBe(false)
  for(const value of [{records:null},{records:[record,record]},{records:[record],omitted:-1}]) expect(isDNSRecordsView(value)).toBe(false)
 })
 it('confirms normalized edits while preserving selected identity and unrelated scope',()=>{
  const patch={id:record.id,revision:record.revision,domain:' New.EXAMPLE.test ',answer:'2001:0db8:0:0::1',notes:'draft'}
  const after={...record,domain:'new.example.test',answer:'2001:db8::1',notes:'draft'}
  expect(dnsRecordConfirmed(record,after,patch)).toBe(true)
  for(const value of [{...after,id:'99'},{...after,domain:'wrong.test'},{...after,answer:'192.0.2.1'},{...after,scopes:[{kind:'device',id:'other'}]},{...after,action:'resolve'},{...after,notes:'wrong'}]) expect(dnsRecordConfirmed(record,value,patch)).toBe(false)
  expect(dnsRecordConfirmed(record,{...record,answer:'192.0.2.1'},{id:record.id,revision:'old',answer:'::ffff:c000:201'})).toBe(true)
 })
})
