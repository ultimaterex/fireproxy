import { expect,it } from 'vitest'
import { isRemoteNeighbors } from './device-remote-neighbors'
it('validates scoped, bounded peer observations',()=>{
 const v={target:'AA:BB:CC:DD:EE:FF',captured_at:1600000000,source_rows:2,omitted:1,neighbors:[{address:'192.0.2.1',last:1700000000.5,count:0,sent_bytes:0,received_bytes:1024}]}
 expect(isRemoteNeighbors(v,'aa:bb:cc:dd:ee:ff')).toBe(true)
 for(const patch of [{target:'wrong'},{source_rows:1},{neighbors:[v.neighbors[0],v.neighbors[0]]},{neighbors:[{address:'SECRET'}]},{neighbors:[{address:'192.0.2.1',sent_bytes:-1}]}])expect(isRemoteNeighbors({...v,...patch},v.target)).toBe(false)
})
