import { user, CON, end, expect } from './qa.mjs'
const p=await user('admin',{fresh:true})
await p.goto(CON); await p.s('first-open'); console.log(p.url())
await end()
