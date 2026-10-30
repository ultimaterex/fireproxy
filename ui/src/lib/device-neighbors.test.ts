import { expect,it } from 'vitest'
import { isDeviceNeighbors } from './device-neighbors'
it('validates scoped, bounded neighbors without comparing host clocks',()=>{const v={target:'AA:BB:CC:DD:EE:FF',captured_at:1600000000,source_rows:2,omitted:1,neighbors:[{mac:'02:00:00:00:00:02',last:1700000000.5,count:0}]};expect(isDeviceNeighbors(v,'aa:bb:cc:dd:ee:ff')).toBe(true);for(const patch of [{target:'wrong'},{source_rows:1},{neighbors:[v.neighbors[0],v.neighbors[0]]},{neighbors:[{mac:'SECRET'}]}])expect(isDeviceNeighbors({...v,...patch},v.target)).toBe(false)})
