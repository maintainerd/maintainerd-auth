import { user, CON, end, show } from './qa.mjs'
const p=await user('admin'); p.on('framenavigated',f=>console.log('nav',f===p.mainFrame()?'main':'frame',f.url().slice(0,140)))
await p.goto(CON+'/dashboard'); await p.waitForTimeout(9000); await show(p,'x',400); await p.s('now'); await end()
