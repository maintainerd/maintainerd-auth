import { user, IDN, end, signin } from './qa.mjs'
const p=await user('x',{fresh:true}); await signin(p,'nobody','x',IDN+'/login')
console.log(await p.getByRole('alert').last().evaluate(e=>{const c=getComputedStyle(e);return JSON.stringify({bg:c.getPropertyValue('--md-alert-bg'),t:c.getPropertyValue('--md-alert-text'),b:c.getPropertyValue('--md-alert-border'),color:c.color,inline:document.documentElement.getAttribute('style').match(/--md-alert[^;]*;/g)})}))
await end()
