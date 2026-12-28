const enc=new TextEncoder()
const decode=(s:string)=>Uint8Array.from(atob(s.replace(/-/g,'+').replace(/_/g,'/')),x=>x.charCodeAt(0))
const encode=(b:Uint8Array)=>btoa(String.fromCharCode(...b)).replace(/\+/g,'-').replace(/\//g,'_').replace(/=+$/,'')
export const slot='cc-remote-v2'
export const computerSlot=(id:string)=>id?slot+':'+id:slot
export const validComputer=(id:string)=>/^[a-f0-9]{64}$/.test(id)
export function pairedComputers(){
  return Object.keys(localStorage).flatMap(key=>{
    if(key===slot)return [{id:'',name:'原有电脑'}]
    if(!key.startsWith(slot+':'))return []
    const id=key.slice(slot.length+1)
    if(!validComputer(id))return []
    return [{id,name:localStorage.getItem('cc-name:'+id)||'电脑 '+id.slice(0,8)}]
  })
}
export class PairRequired extends Error {}
export async function request(Op:string, args:{View?:string,Mode?:string,ID?:string,From?:string,App?:string,Action?:string}={}, invite?:string, computer='', name=''){
  const storageKey=computerSlot(computer)
  const token=invite||localStorage.getItem(storageKey)
  if(!token||!/^[-_A-Za-z0-9]{43}\.[a-f0-9]{64}$/.test(token))throw new PairRequired('请在电脑上生成配对二维码')
  const [raw,ticket]=token.split('.')
  const kid=Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',enc.encode(raw))),n=>n.toString(16).padStart(2,'0')).join('')
  const key=await crypto.subtle.importKey('raw',decode(raw),'AES-GCM',false,['encrypt','decrypt'])
  const iv=crypto.getRandomValues(new Uint8Array(12))
  const plain=enc.encode(JSON.stringify({...args,Op,At:Math.floor(Date.now()/1000)}))
  const cipher=await crypto.subtle.encrypt({name:'AES-GCM',iv,additionalData:enc.encode('request:'+kid)},key,plain)
  const box=encode(new Uint8Array([...iv,...new Uint8Array(cipher)]))
  const res=await fetch('/api/rpc',{method:'POST',headers:{'Content-Type':'application/json','X-Device':kid,'X-Ticket':ticket,...(computer?{'X-Computer':computer}:{})},body:JSON.stringify({kid,box}),redirect:'error',signal:AbortSignal.timeout(70000)})
  if(res.status===401)throw new PairRequired('凭据无效，请核对时间或重新扫码')
  if(!res.ok)throw Error(res.status>=500&&res.status!==503?'连接中断，请刷新确认结果':(await res.text()).slice(0,90))
  const data=decode(await res.text())
  const clear=await crypto.subtle.decrypt({name:'AES-GCM',iv:data.slice(0,12),additionalData:enc.encode('response:'+box)},key,data.slice(12))
  const result=JSON.parse(new TextDecoder().decode(clear))
  if(!invite&&localStorage.getItem(storageKey)!==token)throw new PairRequired('设备配对已变更，请刷新')
  if(Op==='pair'){
    if(!result.Key)throw new PairRequired('配对失败，请重新扫码')
    if(computer&&name)localStorage.setItem('cc-name:'+computer,name.slice(0,60))
    localStorage.setItem(storageKey,result.Key)
  }
  if(Op==='logout'){
    localStorage.removeItem(storageKey)
    if(computer)localStorage.removeItem('cc-name:'+computer)
  }
  return {...result,DeviceCode:kid.slice(0,10)}
}
