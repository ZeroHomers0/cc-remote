export type Card={Modes?:string[],View?:string,Mode?:string,Badges?:string[],CanDirect?:boolean,Quota?:string,Official?:boolean,Status?:string,Action?:string,Hint?:string,ID:string,Label:string,Plan:string,Current:boolean,Five:number,Week:number,FiveReset:string,WeekReset:string}
export function emailSuffix(name:string){
 return name.match(/ \([^()\s]+@[^()\s]+\)$/)?.[0]||''
}
export function quotaLines(c:Card){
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
