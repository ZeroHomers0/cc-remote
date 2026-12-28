import { DurableObject } from 'cloudflare:workers'

const fail = (status, text) => new Response(text, {status, headers:{'Cache-Control':'no-store'}})
const enc = new TextEncoder()
const hex = buf => [...new Uint8Array(buf)].map(b=>b.toString(16).padStart(2,'0')).join('')
const sha = async s => hex(await crypto.subtle.digest('SHA-256',enc.encode(s)))
const valid = s => typeof s==='string' && /^[a-f0-9]{64}$/.test(s)
async function check(secret, kid, sig) {
  if(!valid(kid)||!valid(sig)) return false
  const k=await crypto.subtle.importKey('raw',enc.encode(secret),{name:'HMAC',hash:'SHA-256'},false,['verify'])
  return crypto.subtle.verify('HMAC',k,Uint8Array.from(sig.match(/../g),x=>parseInt(x,16)),enc.encode(kid))
}

export default {
  async fetch(req,env) {
    const {pathname,origin}=new URL(req.url)
    if(!pathname.startsWith('/api/')){
      const asset=await env.ASSETS.fetch(req)
      const h=new Headers(asset.headers)
      h.set('Content-Security-Policy',"default-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; style-src 'self' 'unsafe-inline'")
      h.set('Referrer-Policy','no-referrer')
      h.set('X-Content-Type-Options','nosniff')
      h.set('Cache-Control','no-cache')
      return new Response(asset.body,{status:asset.status,headers:h})
    }
    const route=req.headers.get('X-Computer')
    const host=pathname==='/api/host'
    let secret=env.RELAY_SECRET
    if(route!==null){
      if(!valid(route))return fail(400,'电脑编号无效')
      let keys
      try{keys=JSON.parse(env.RELAY_COMPUTERS||'[]')}catch{return fail(503,'电脑配置无效')}
      if(!Array.isArray(keys))return fail(503,'电脑配置无效')
      secret=undefined
      for(const key of keys){
        if(typeof key==='string' && /^ccr1\.[a-f0-9]{64}$/.test(key) && key!==env.RELAY_SECRET && await sha(key)===route){
          secret=key
          break
        }
      }
      if(!secret)return fail(401,'电脑已移除或配对无效')
    }
    if(!secret || !/^[!-~]{32,128}$/.test(secret))return fail(503,'尚未设置连接密钥')
    if(host){
      if(req.method!=='GET'||req.headers.get('Upgrade')?.toLowerCase()!=='websocket'||req.headers.has('Origin'))return fail(403,'拒绝连接')
      const auth=req.headers.get('Authorization')||''
      if(auth.length!==secret.length+7||!crypto.subtle.timingSafeEqual(enc.encode(await sha(auth)),enc.encode(await sha('Bearer '+secret))))return fail(403,'连接密钥错误')
    }else{
      if(pathname!=='/api/rpc'||req.method!=='POST'||req.headers.get('Origin')!==origin||req.headers.get('Content-Type')!=='application/json')return fail(403,'请求无效')
      if(!await check(secret,req.headers.get('X-Device'),req.headers.get('X-Ticket')))return fail(401,'请重新配对')
      if(!Number(req.headers.get('Content-Length'))||Number(req.headers.get('Content-Length'))>4096)return fail(413,'请求过大')
    }
    return env.RELAY.getByName(await sha(secret)).fetch(req)
  }
}

export class Relay extends DurableObject {
  pending=new Map()
  constructor(ctx,env){
    super(ctx,env)
    ctx.setWebSocketAutoResponse(new WebSocketRequestResponsePair('ping','pong'))
  }
  async fetch(req){
    const active=this.ctx.getWebSockets('host')
    if(new URL(req.url).pathname==='/api/host'){
      for(const ws of active)ws.close(4001,'replaced')
      this.disconnect()
      const [client,server]=Object.values(new WebSocketPair())
      this.ctx.acceptWebSocket(server,['host'])
      return new Response(null,{status:101,webSocket:client})
    }
    const ws=active.find(s=>s.readyState===1)
    if(!ws)return fail(503,'电脑未连接，请先启动 CC Switch')
    const msg=await req.json().catch(()=>null)
    if(!msg||!valid(msg.kid)||msg.kid!==req.headers.get('X-Device')||typeof msg.box!=='string'||!/^[A-Za-z0-9_-]{40,3000}$/.test(msg.box))return fail(400,'请求无效')
    if(this.pending.size)return fail(409,'电脑正在处理请求，请稍后刷新')
    const id=crypto.randomUUID()
    return new Promise(resolve=>{
      const timer=setTimeout(()=>finish(fail(504,'请求超时，请刷新确认结果')),65000)
      const finish=response=>{clearTimeout(timer);this.pending.delete(id);resolve(response)}
      this.pending.set(id,finish)
      try{ws.send(JSON.stringify({id,kid:msg.kid,box:msg.box}))}
      catch{finish(fail(503,'电脑连接已断开'))}
    })
  }
  webSocketMessage(ws,data){
    if(typeof data!=='string'||data.length>131072)return
    let msg
    try{msg=JSON.parse(data)}catch{return}
    const done=this.pending.get(msg.id)
    if(!done)return
    done(msg.box?new Response(msg.box,{headers:{'Cache-Control':'no-store'}}):fail(401,'配对失效或请求无效，请检查设备时间'))
  }
  disconnect(){for(const done of this.pending.values())done(fail(503,'电脑已断开，请刷新确认结果'))}
  webSocketClose(ws){if(!this.ctx.getWebSockets('host').some(s=>s!==ws&&s.readyState===1))this.disconnect()}
  webSocketError(ws){this.webSocketClose(ws)}
}
