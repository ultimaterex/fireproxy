import { expect,it } from 'vitest'
import { isBlockCapture } from './block-capture'
const record={device:'02:00:00:00:00:01',destination:'example.test',count:3}
const entry={kind:'block::country',source_records:2,omitted:1,records:[record]}
const v={begin:1700000000,end:1700086400,captured_at:1600000000,omitted:0,buckets:[{timestamp:1700000100,duration:86400,entries:[entry]}]}
it('checks scope and count reconciliation without comparing different clocks',()=>{expect(isBlockCapture(v)).toBe(true);for(const patch of [{end:v.end+1},{buckets:[{...v.buckets[0],timestamp:1}]},{buckets:[{...v.buckets[0],entries:[{...entry,omitted:0}]}]}])expect(isBlockCapture({...v,...patch})).toBe(false)})
