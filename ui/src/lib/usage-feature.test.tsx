import {expect,it} from 'vitest'
import {renderToStaticMarkup} from 'react-dom/server'
import {usageFeatureChanges,usageFeatureDraft} from './usage-feature'
import {UsageFeatureEditor} from '@/tabs/UsageFeatureEditor'
import {createAnon} from './anonymity'
const view={enabled:true,can_enable:true,revision:'a'.repeat(64)}
it('keeps an absent override separate from an enabled reported feature',()=>{expect(usageFeatureDraft(view)).toBe('');expect(usageFeatureChanges(view,'on')).toMatchObject({changed:true,valid:true,patch:{enabled:true}});expect(usageFeatureChanges(view,'')).toMatchObject({changed:false,valid:false})})
it('guards activation without blocking explicit disable',()=>{expect(usageFeatureChanges({...view,can_enable:false},'on').valid).toBe(false);expect(usageFeatureChanges({...view,can_enable:false},'off').valid).toBe(true);expect(usageFeatureChanges({...view,override:false},'off').changed).toBe(false)})
it('hides plan feature controls under anonymity',()=>{const html=renderToStaticMarkup(<UsageFeatureEditor anon={createAnon('synthetic')} />);expect(html).toContain('unavailable in anonymity mode');expect(html).not.toContain('Global plan feature override')})
