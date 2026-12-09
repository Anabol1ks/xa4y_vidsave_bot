export type Period = "24h" | "7d" | "30d" | "all"
export type Platform = "tiktok" | "instagram" | "youtube"
export type Chat = "all" | "private" | "group"
export type Counts = {requests:number; success:number; failed:number}
export type Distribution = {samples:number; p50_ms:number|null; p95_ms:number|null}
export type Breakdown = Counts & {key:string}
export type ErrorRow = {status:string; count:number}
export type Analytics = {
 period:Period; generated_at:string; start:string; tracking_since:string|null
 counts:Counts; previous?:Counts; success_rate:number|null
 timeline:(Counts & {start:string})[]; platforms:Breakdown[]; delivery:Breakdown[]
 errors:ErrorRow[]; latency:Distribution
}
export type Overview = {analytics:Analytics;users_since_tracking:number;active_users:number;new_users:number;dau:number;wau:number;mau:number;historical_cached_links:number}
export type User = {id:number;telegram_user_id?:number;username?:string;first_name?:string;last_name?:string;telegram_language?:string;interface_language?:string;profile_updated_at?:string|null;first_seen_at:string;last_seen_at:string;requests:number;success:number}
export type Page<T> = {items:T[];next_cursor:number|null}
export type Settings = {version:number;maintenance:boolean;tiktok:boolean;instagram:boolean;youtube:boolean;photos:boolean;fallback:boolean;compression:boolean;batch:boolean;batch_limit:number;user_limit:number}
export type SettingsView = {desired:Settings;effective:Settings;deployment_ceilings:Settings;smart_queue_locked:boolean;instagram_posts_locked:boolean}
export type Patch = Partial<Omit<Settings,"version">> & {expected_version:number;confirm?:boolean}
export type Audit = {id:number;action:string;before:Record<string,unknown>;after:Record<string,unknown>;created_at:string}
export type Cache = {id:number;platform:string;hit_count:number;created_at:string;last_used_at:string}
export type RuntimeStart = {id:number;revision:string;started_at:string}
export type BotView = {
 generated_at:string;started_at:string;revision:string;ready:boolean
 queue:{enabled:boolean;workers:number;running:number;pending:number;pending_limit:number;admitted:number;joined_total:number;rejected_total:number;timed_out_total:number}
 runtime_since_start:{
 extractors:{name:string;platform:string;attempts:number;success:number;failure:number;last_success:string|null;last_failure:string|null}[]
 queue_wait_recent:Distribution;fallback_attempts:number;fallback_success:number;fallback_failure:number;fallback_skipped:number;cache_send_failures:number;stale_video_ids:number
 compression_active:number;compression_attempts:number;compression_success:number;compression_failure:number;compression_input_bytes:number;compression_output_bytes:number;compression_time_recent:Distribution
 }
 successful_latency_24h:(Distribution & {platform:string;delivery:string})[];errors_24h:ErrorRow[]
 video_cache_rows:number;photo_cache_rows:number;instagram_post_cache_rows:number;effective_settings:Settings
}
export class ApiError extends Error {
 constructor(public status:number,public code:string){super(code);this.name="ApiError"}
}
export function params(values:Record<string,string|number|boolean|null|undefined>){
 const q=new URLSearchParams()
 for(const [k,v] of Object.entries(values))if(v!==null&&v!==undefined&&v!=="")q.set(k,String(v))
 return q.size?"?"+q.toString():""
}
export async function api<T>(path:string, options:{method?:"GET"|"POST"|"PATCH";body?:unknown;signal?:AbortSignal;auth?:boolean}={}):Promise<T>{
 const response=await fetch("/api/admin/v1"+path,{method:options.method??"GET",credentials:"same-origin",cache:"no-store",redirect:"error",signal:options.signal,headers:options.body===undefined?{Accept:"application/json"}:{Accept:"application/json","Content-Type":"application/json"},body:options.body===undefined?undefined:JSON.stringify(options.body)})
 if(!response.ok){
  let code="http_error"
  try{const data=await response.json();if(typeof data.error==="string")code=data.error}catch{}
  if(options.auth!==false&&(response.status===401||code==="owner_required"))window.dispatchEvent(new CustomEvent("xa4y:session-lost"))
  throw new ApiError(response.status,code)
 }
 if(!response.headers.get("content-type")?.includes("application/json"))throw new ApiError(502,"invalid_response")
 return await response.json() as T
}
export function errorText(error:unknown){
 if(error instanceof ApiError){
  const messages:Record<string,string>={settings_version_conflict:"Настройки изменились. Обновили данные, повтори действие.",cache_busy:"Очередь занята. Повтори, когда загрузки завершатся.",invalid_settings:"Настройка недоступна или превышает допустимый лимит.",owner_required:"Доступ только владельцу.",invalid_init_data:"Не удалось подтвердить вход. Открой Mini App заново.",reopen_mini_app:"Открой Mini App заново.",origin_denied:"Адрес приложения не разрешён.",authentication_required:"Сессия истекла. Открой Mini App заново.",api_busy:"Бот занят. Попробуй обновить данные.",auth_busy:"Вход временно недоступен.",invalid_response:"Сервер вернул неожиданный ответ."}
  return messages[error.code]??"Сервис временно недоступен."
 }
 return "Нет связи с сервером. Проверь подключение."
}
