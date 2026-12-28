import { user, CON, end } from './qa.mjs'
const p=await user('admin'); for (const r of ['permissions','workload-identity','events']){await p.goto(CON+'/'+r);await p.waitForTimeout(1500);await p.s(r)}
const q=await user('noah'); await q.goto(CON+'/dashboard'); await q.waitForTimeout(2500); await q.s('noah-dash'); await q.keep(); await p.keep(); await end()
