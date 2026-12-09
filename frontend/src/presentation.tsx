import { Area, AreaChart, Bar, BarChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts"
import type {Analytics} from "./api"
export const format=(n:number|null|undefined)=>n==null?"—":new Intl.NumberFormat("ru-RU").format(n)
export const percent=(n:number|null|undefined)=>n==null?"—":new Intl.NumberFormat("ru-RU",{maximumFractionDigits:1}).format(n)+"%"
export const duration=(n:number|null|undefined)=>n==null?"—":format(Math.round(n/100)/10)+" с"
export const date=(v:string|null|undefined)=>v?new Intl.DateTimeFormat("ru-RU",{timeZone:"Europe/Moscow",day:"2-digit",month:"short",hour:"2-digit",minute:"2-digit"}).format(new Date(v)):"—"
export const platforms:Record<string,string>={tiktok:"TikTok",instagram:"Instagram",youtube:"YouTube"}
export const deliveryNames:Record<string,string>={fresh:"Новая загрузка",source:"Кэш по ссылке",hash:"Кэш по SHA256",shared:"Общая загрузка"}
export const errorNames:Record<string,string>={busy:"Очередь или лимит",internal_error:"Внутренняя ошибка",send_error:"Ошибка отправки",auth_required:"Требуется вход",unsupported_url:"Неподдерживаемая ссылка",invalid_url:"Некорректная ссылка",not_found:"Медиа недоступно",download_error:"Ошибка загрузки",too_large:"Слишком большой файл"}
export function points(a:Analytics){return (a.timeline??[]).map(p=>{const known=p.requests>0||!!a.tracking_since&&Date.parse(p.start)>=Date.parse(a.tracking_since);return {date:new Intl.DateTimeFormat("ru-RU",a.period==="24h"?{timeZone:"Europe/Moscow",hour:"2-digit",minute:"2-digit"}:{timeZone:"Europe/Moscow",day:"numeric",month:"short"}).format(new Date(p.start)),requests:known?p.requests:null,success:known?p.success:null,errors:known?p.failed:null}})}
export function Section({title,aside,children}:{title:string;aside?:React.ReactNode;children:React.ReactNode}){
 return <section className="section"><div className="section-heading"><h2>{title}</h2>{aside}</div>{children}</section>
}
export function Metric({label,value,detail}:{label:string;value:string;detail?:string}){
 return <div className="metric"><div className="muted">{label}</div><strong>{value}</strong>{detail&&<small>{detail}</small>}</div>
}
export function Status({children="Бот работает",kind="success"}:{children?:React.ReactNode;kind?:"success"|"warning"|"danger"|"neutral"}){
 return <span className={"status "+kind}><i aria-hidden/>{children}</span>
}
const names:Record<string,string>={requests:"Запросы",success:"Доставки",errors:"Ошибки"}
export function Trend({data,mode="area",metric="requests"}:{data:{date:string;requests:number|null;success:number|null;errors:number|null}[];mode?:"area"|"bar";metric?:"requests"|"success"|"errors"}){
 const common=<><CartesianGrid vertical={false} stroke="var(--line)" strokeDasharray="3 4"/><XAxis dataKey="date" tickLine={false} axisLine={false} tick={{fontSize:11,fill:"var(--muted-fg)"}} minTickGap={18}/><YAxis width={35} tickLine={false} axisLine={false} tick={{fontSize:10,fill:"var(--muted-fg)"}} tickFormatter={v=>v>=1000?(v/1000).toFixed(1)+"к":String(v)}/><Tooltip cursor={{stroke:"var(--line)",fill:"var(--hover)"}} contentStyle={{background:"var(--surface)",border:"1px solid var(--line)",borderRadius:8,fontSize:12,color:"var(--fg)"}} labelStyle={{color:"var(--fg)"}} itemStyle={{color:"var(--fg)"}} formatter={(v)=>[v==null?"—":format(Number(v)),names[metric]]}/></>
 return <div className="trend" role="group" aria-label={"График: "+names[metric]}><ResponsiveContainer width="100%" height="100%" minWidth={0}>{mode==="area"?<AreaChart accessibilityLayer data={data} margin={{top:8,right:12,bottom:0,left:0}}>{common}<defs><linearGradient id="pulse-fill" x1="0" x2="0" y1="0" y2="1"><stop offset="0%" stopColor="var(--accent)" stopOpacity={.18}/><stop offset="100%" stopColor="var(--accent)" stopOpacity={.01}/></linearGradient></defs><Area type="linear" dataKey={metric} stroke={metric==="errors"?"var(--danger-fg)":"var(--accent)"} strokeWidth={2} fill="url(#pulse-fill)" isAnimationActive={false} activeDot={{r:4}}/></AreaChart>:<BarChart accessibilityLayer data={data} margin={{top:8,right:12,bottom:0,left:0}}>{common}<Bar dataKey={metric} fill={metric==="errors"?"var(--danger-fg)":"var(--accent)"} radius={[4,4,0,0]} isAnimationActive={false} maxBarSize={38}/></BarChart>}</ResponsiveContainer><span className="sr-only">{data.map(x=>x.date+": "+x[metric]).join("; ")}</span></div>
}
