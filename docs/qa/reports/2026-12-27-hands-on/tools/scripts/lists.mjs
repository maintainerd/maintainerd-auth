import * as q from './qa.mjs'
const a=await q.user('admin');for(const [w,h,t] of [[1280,800,''],[390,844,'m']]){await a.setViewportSize({width:w,height:h});for(const l of ['roles','registration-flows','invites']){await a.goto(q.CON+'/'+l);await a.waitForTimeout(1300);await a.s('li'+t+'-'+l)}}
await q.end()
