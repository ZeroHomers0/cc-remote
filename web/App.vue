<script setup lang="ts">
import {computed,ref,shallowRef} from 'vue'
type App={ID:string,Label:string,Count:number}
const apps=ref<App[]>([]), selected=ref(localStorage.getItem('cc-app')||'codex')
const active=computed(()=>apps.value.find(a=>a.ID===selected.value))
type Card={Modes?:string[],View?:string,Mode?:string,Badges?:string[],CanDirect?:boolean,Quota?:string,Official?:boolean,Status?:string,Action?:string,Hint?:string,ID:string,Label:string,Plan:string,Current:boolean,Five:number,Week:number,FiveReset:string,WeekReset:string}
const cards=ref<Card[]>([]), busy=ref(false), error=ref(''), message=ref(''), paired=ref(false), updated=ref('')
const mode=computed(()=>cards.value.find(c=>c.Mode)?.Mode)
const view=computed(()=>cards.value.find(c=>c.View)?.View)
const modes=computed(()=>cards.value.find(c=>c.Modes?.length)?.Modes||[])
const current=computed(()=>cards.value.find(c=>c.Current))
const score=(c:Card)=>Math.min(c.Five,c.Week)
const best=computed(()=>cards.value.filter(c=>c.Action==='切换'&&!c.Hint&&!c.Current&&score(c)>0&&!/用完|过期|到期|失效|每月/.test(c.Quota||'')).sort((a,b)=>score(b)-score(a))[0])
const dialog=ref<HTMLDialogElement>(), target=ref<Card>()
const needPair=ref(false),deviceCode=ref('')
function emailSuffix(name:string){
 return name.match(/ \([^()\s]+@[^()\s]+\)$/)?.[0]||''
}
const activity=ref(''),readingOptions=ref(false)
function quotaLines(c:Card){
 const raw=c.Quota||[
  c.Five>=0?'5 小时剩余 '+c.Five+'% '+c.FiveReset:'',
  c.Week>=0?'每周剩余 '+c.Week+'% '+c.WeekReset:''
 ].join('\n')
 const usedDefault=/已用\s*\d/.test(raw)&&!raw.includes('剩余')
 return raw.split(/\n|(?<!·)\s+(?=每[周月日年])/).map(line=>line.trim()).filter(Boolean).map(text=>{
  const reset=text.match(/[\d天小时分钟秒dhms]+后重置$/)?.[0]||''
  const body=text.slice(0,text.length-reset.length).trim()
  const parts=body.split(/(\d+(?:\.\d+)?%)/)
  const bars=Array.from(body.matchAll(/(\d+(?:\.\d+)?)%/g), (match,i)=>{
    const value=Number(match[1])
    const label=parts[2*i].replace(/^.*·/,'').trim()
    const used=/已用$/.test(label)||(!label.includes('剩余')&&usedDefault)
    const left=used?100-value:value
    return {label:label+(/已用|剩余/.test(label)?'':used?'已用':'剩余'),value,low:left<20,empty:left<=0}
  })
  if(!bars.length&&body.endsWith('已用完'))bars.push({label:body,value:0,low:true,empty:true})
  return {reset,parts,bars,merged:bars.length>1&&body.includes("·"),warning:/用完|已过期|已到期|失效|不足|耗尽|失败|待刷新/.test(text)}
 })
}
const displayCards=computed(()=>cards.value.map(c=>({...c,lines:quotaLines(c),email:emailSuffix(c.Label)})))
import {request,PairRequired} from './relay'
async function run(action:string,key?:string,choice?:string){
 if(busy.value)return
 readingOptions.value=action==='view'&&choice!=='直连'&&choice!==mode.value
 activity.value=action==='view'?'读取'+choice+'…':action==='switch'?'正在切换…':action==='logout'?'正在解绑…':key?'正在配对…':'正在同步…'
 busy.value=true;error.value='';message.value=''
 try{
  if(action==='logout'){await request('logout');paired.value=false;needPair.value=true;cards.value=[];apps.value=[];return}
  if(key)await request('pair',{},key)
  const change=action==='switch'
  const result=change?await request('switch',{App:selected.value,View:view.value,Mode:mode.value,Action:choice??target.value?.Action,ID:target.value?.ID,From:current.value?.ID}):await request('cards',{App:selected.value,View:action==='view'?choice:undefined})
  apps.value=result.Apps??[{ID:'codex',Label:'Codex',Count:result.Cards?.length||0}]
  selected.value=result.App||'codex'
  localStorage.setItem('cc-app',selected.value)
  cards.value=result.Cards||[]
  if(result.Error)throw Error(result.Error)
  if(!result.Apps)throw Error('请更新电脑端 CC Remote 后再切换供应商')
  deviceCode.value=result.DeviceCode;paired.value=true;needPair.value=false
  updated.value=new Date().toLocaleTimeString('zh-CN',{hour12:false})
  if(change){
    message.value=choice==='仍然直连切换'?'已直连切换。该供应商需要路由，当前可能无法使用。':active.value?.Label+' 已更新。'
    if(selected.value==='codex'&&target.value?.Action!=='路由到此'){
      message.value+=' 若仍提示额度不足，在 T3 Code 当前对话的命令面板中选择「重启智能体会话」，再发送「继续」。'
    }
  }
 }catch(e){if(e instanceof PairRequired){needPair.value=true;paired.value=false;cards.value=[];apps.value=[]};error.value=e instanceof DOMException&&e.name==='TimeoutError'?'请求超时，请刷新确认电脑端状态。':e instanceof TypeError?'无法连接，请检查电脑和网络状态':String((e as Error).message);if(action!=='logout')cards.value=[]}
 finally{busy.value=false;readingOptions.value=false}
}
type InstallEvent=Event & {prompt():Promise<unknown>}
const installPrompt=shallowRef<InstallEvent>()
const standalone=matchMedia('(display-mode: standalone)')
const installed=ref(standalone.matches)
const panel=ref<'switch'|'more'|'logout'|'install'>('more')
const canRecommend=computed(()=>best.value&&current.value&&score(current.value)>=0&&score(best.value)>score(current.value))
window.addEventListener('beforeinstallprompt',e=>{
  e.preventDefault()
  installPrompt.value=e as InstallEvent
})
window.addEventListener('appinstalled',()=>{installed.value=true;installPrompt.value=undefined})
standalone.addEventListener('change',e=>{installed.value=e.matches})
function show(view:typeof panel.value,c?:Card){
  panel.value=view
  target.value=c
  if(!dialog.value?.open)dialog.value?.showModal()
}
async function install(){
  const event=installPrompt.value
  if(event){
    installPrompt.value=undefined
    try{await event.prompt();return}catch{}
  }
  show('install')
}
const confirmation=computed(()=>{
 const name=active.value?.Label
 switch(target.value?.Action){
 case '开始路由':return name+' 的请求将经本机 CC Switch 转发到所选供应商。请保持 CC Switch 运行。'+(mode.value==='聚合'?'退出聚合后，聚合模型将不可用。':'')
 case '切换到聚合模式':return '将此供应商设为聚合默认。保留电脑端的聚合成员和子代理设置，暂停故障转移。部分客户端需要重启才能看到聚合模型。'
 case '开启路由':return '直连切换过去，'+name+' 会无法使用它。开始路由会改写连接配置，请求经本机代理转发，请保持 CC Switch 运行。'
 case '路由到此':return name+' 的后续请求将通过本机代理转发给这个供应商。'
 case '回到直连并使用':return name+' 将退出路由或聚合并恢复直连。聚合模型将不再可用，请先结束当前任务。'
 default:return '将更改电脑上的 '+name+' 配置，请先等当前任务完成。'
 }
})
function selectApp(app:App,event:Event){
 if(busy.value||selected.value===app.ID)return
 ;(event.currentTarget as HTMLElement).scrollIntoView({inline:'nearest',block:'nearest'})
 selected.value=app.ID;cards.value=[];updated.value='';target.value=undefined
 run('read')
}
function load(){
 const key=new URLSearchParams(location.hash.slice(1)).get('pair')
 if(key)history.replaceState(null,'','/')
 run('read',key||undefined)
}
window.addEventListener('hashchange',load)
load()
</script>
<template>
<main>
  <header>
    <progress v-if="busy" class="activity" :aria-label="activity"></progress>
    <img src="/icon192.png" alt="" width="30" height="30">
    <b>CC Remote</b>
    <button class="icon push" :disabled="busy" @click="run('read')" aria-label="刷新额度">
      <svg :class="{spin:busy}" viewBox="0 0 24 24"><path d="M20 10a8 8 0 1 0-.9 6M20 4v6h-6"/></svg>
    </button>
    <button class="icon" aria-label="更多操作" @click="show('more')">
      <svg viewBox="0 0 24 24"><path d="M5 12h.1M12 12h.1M19 12h.1" stroke-width="3.2"/></svg>
    </button>
  </header>
  <nav v-if="apps.length>1" aria-label="应用">
    <button v-for="app in apps" :key="app.ID" :aria-pressed="selected===app.ID" :disabled="busy" @click="selectApp(app,$event)">
      {{app.Label}}<span>{{app.Count}}</span>
    </button>
  </nav>
  <div v-if="mode&&modes.length" class="modes" role="group" aria-label="连接模式">
    <button v-for="item in modes" :key="item" :aria-pressed="item===view" :disabled="busy" :data-mode="item" @click="item!==view&&run('view',undefined,item)">
      {{item}}<span v-if="mode===item" class="mode">生效中</span>
    </button>
  </div>
  <div class="title">
    <h1>{{apps.length===1?active?.Label+" 供应商":"供应商"}}</h1>
    <span v-if="mode&&!modes.length" class="mode" :data-mode="mode" :aria-label="'当前生效模式：'+mode">{{mode}}</span>
    <small class="push" aria-live="polite">{{busy?activity:needPair?'未配对':error?'同步失败':updated?updated+' 更新':''}}</small>
  </div>
  <small v-if="readingOptions" class="preview-note" role="status">正在从电脑读取可选供应商，约需 15 秒。请勿操作桌面弹窗。</small>
  <small class="preview-note" v-else-if="view&&view!==mode">当前仍为{{mode}}。{{view==='聚合'?'选择默认供应商':view==='路由'?'选择路由目标':'选择直连供应商'}}并确认后生效。</small>
  <p class="alert" role="alert" v-if="error&&!needPair">{{error}}<button @click="run('read')" :disabled="busy">重新读取</button></p>
  <p role="status" v-if="message">{{message}}</p>
  <section v-if="needPair&&!busy">
    <strong>连接这台手机</strong>
    <p>{{error||'请在电脑上生成配对二维码'}}，用手机扫码后选择在 Edge 中打开。</p>
  </section>
  <p v-if="!busy&&paired&&!apps.length&&!error">暂无供应商。请在 CC Switch 中启用应用并配置供应商。</p>
  <div class="loading" v-if="busy&&!cards.length" aria-label="加载中"><div></div><div></div></div>
  <section v-for="c in displayCards" :key="c.ID" :class="{current:c.Current}">
    <div class="line">
      <div class="identity">
      <strong>{{c.Label.slice(0,c.Label.length-c.email.length)}}</strong>
      <span v-if="c.Official" class="plan">官方</span>
      <span v-for="badge in c.Badges" :key="badge" class="plan">{{badge}}</span>
      <span v-if="c.Plan" class="plan">{{c.Plan}}</span>
      <small class="email" v-if="c.email">{{c.email.trim()}}</small>
      <small v-if="c.Hint" class="hint">{{c.Hint}}</small>
      </div>
      <span v-if="c.Current" class="selected push"><i></i>{{c.Status||'使用中'}}</span>
      <button v-else-if="c.Action" class="switch push" :aria-label="c.Action" :class="{route:c.Action.includes('路由')}" :disabled="busy" @click="show('switch',c)">{{c.Action==='开启路由'?'切换':c.Action==='切换到聚合模式'?'设为默认':c.Action==='回到直连并使用'?'回到直连':c.Action}}</button>
    </div>
    <div v-if="c.lines.length" class="meters">
      <div v-for="(row,i) in c.lines" :key="i" class="meter" :class="{warning:row.warning}">
        <div class="split" v-if="row.merged">
          <span v-for="(bar,k) in row.bars" :key="k">{{bar.label}} <b :class="{low:bar.low,empty:bar.empty}">{{bar.value}}%</b></span>
        </div>
        <span v-else><template v-for="(part,j) in row.parts" :key="j"><b v-if="j%2" :class="{low:row.bars[(j-1)/2]?.low,empty:row.bars[(j-1)/2]?.empty}">{{part}}</b><template v-else>{{part}}</template></template></span>
        <small v-if="row.reset&&!row.merged">{{row.reset}}</small>
        <div class="tracks" v-if="row.bars.length">
          <progress v-for="(bar,k) in row.bars" :key="k" :aria-label="bar.label" :value="bar.value" max="100"
            :class="{warn:bar.low,exhausted:bar.empty}"></progress>
        </div>
        <small v-if="row.reset&&row.merged" class="combined">最早 {{row.reset}}</small>
      </div>
    </div>
  </section>
  <button v-if="cards.length>2&&canRecommend&&best" class="wide" :disabled="busy" @click="show('switch',best)">切换到更高额度 · {{best?.Label}}</button>
  <button v-if="!installed&&paired" class="install" @click="install">
    <svg viewBox="0 0 24 24"><path d="M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4"/></svg>
    安装到主屏幕
  </button>
  <dialog ref="dialog" aria-labelledby="heading" @click.self="dialog?.close()">
    <div class="content">
      <div class="line">
        <strong id="heading">{{({switch:target?.Action==='开启路由'?target.Label+' 需要路由':target?.Action+' · '+target?.Label+'？',logout:'解除本机配对？',more:'更多操作',install:'安装到主屏幕'})[panel]}}</strong>
        <button class="icon push" aria-label="关闭" @click="dialog?.close()"><svg viewBox="0 0 24 24"><path d="m6 6 12 12M6 18 18 6"/></svg></button>
      </div>
      <template v-if="panel==='more'">
        <p v-if="paired">本机编号 · {{deviceCode}}</p>
        <p>额度来自 CC Switch。名称、顺序和用量跟随桌面卡片。</p>
        <button v-if="canRecommend&&best&&!busy" class="wide" :disabled="busy" @click="show('switch',best)">切换到更高额度 · {{best?.Label}}</button>
        <button v-if="paired" class="wide danger" :disabled="busy" @click="show('logout')">解除本机配对</button>
      </template>
      <template v-else-if="panel==='install'">
        <p>在安卓 Edge 中打开本页，点底部菜单 ☰，选择「添加到手机」或「添加到主屏幕」，再按提示确认。</p>
        <p>如只提供快捷方式，也可将它固定到桌面。请使用已配对的浏览器。</p>
      </template>
      <template v-else>
        <p>{{panel==='switch'?confirmation:'下次连接需要重新扫码。'}}</p>
        <div v-if="panel==='switch'&&target?.Action==='开启路由'" class="choices">
          <button autofocus @click="dialog?.close()">取消</button>
          <button v-if="target.CanDirect" :disabled="busy" @click="dialog?.close();run('switch',undefined,'仍然直连切换')">仍然直连切换</button>
          <button class="primary" :disabled="busy" @click="dialog?.close();run('switch')">开始路由并使用它</button>
        </div>
        <div v-else class="actions"><button @click="dialog?.close()">取消</button><button class="primary" :disabled="busy" @click="dialog?.close();run(panel)">{{panel==='switch'?'确认'+target?.Action:'解除配对'}}</button></div>
      </template>
    </div>
  </dialog>
</main>
</template>
<style src="./style.css"></style>
