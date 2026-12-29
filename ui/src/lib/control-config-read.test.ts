import { expect, it } from 'vitest'
import { isAdBlockConfigView } from './adblock-config'
import { categoryLabel, isCategoryControlsView } from './category-controls'
it('validates an unknown reported Ad Block mode without inventing a supported setting',()=>{
 expect(isAdBlockConfigView({revision:'reported',writable:false})).toBe(true)
 expect(isAdBlockConfigView({revision:'reported',writable:false,mode:'source-specific'})).toBe(true)
 for(const value of [null,{}, {revision:'reported',writable:true,mode:false},{revision:'',writable:true}])expect(isAdBlockConfigView(value)).toBe(false)
})
it('validates category inventory and capability subviews before replacing prior observations',()=>{
 const row={rule:{id:'42',action:'block',type:'category',target:'synthetic-category',disabled:false,hitCount:0},scope_known:false,scopes:[]}
 const valid={rules:[row],app_capabilities:{apps:[{id:'synthetic-app',acl:false}]},custom_definitions:{categories:[{id:'synthetic-category',name:'Synthetic category',element_count:0}]}}
 expect(isCategoryControlsView(valid)).toBe(true)
 expect(isCategoryControlsView({rules:[]})).toBe(true)
 for(const value of [null,{}, {...valid,rules:[row,row]},{...valid,app_capabilities:{apps:[{id:'app',acl:'false'}]}},{...valid,custom_definitions:{categories:[{id:'category',element_count:-1}]}},{...valid,custom_definitions:null}])expect(isCategoryControlsView(value)).toBe(false)
 expect(categoryLabel('__proto__')).toBe('__proto__')
 expect(categoryLabel('constructor')).toBe('constructor')
})
