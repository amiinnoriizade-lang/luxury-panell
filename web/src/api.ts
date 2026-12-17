export type Administrator={id:string;username:string;role:string};
export type PanelStatus={name:string;status:string;database:string;timestamp:string;capabilities:Record<string,boolean>};
type LoginResponse={administrator:Administrator;csrf_token:string};
const apiBase=import.meta.env.BASE_URL.endsWith("/")?import.meta.env.BASE_URL:import.meta.env.BASE_URL+"/";
function endpoint(path:string){return apiBase+path.replace(/^\/+/,"");}
async function request<T>(path:string,init?:RequestInit):Promise<T>{
  const headers=new Headers(init?.headers);
  if(!headers.has("Content-Type"))headers.set("Content-Type","application/json");
  const response=await fetch(endpoint(path),{...init,credentials:"same-origin",headers});
  if(!response.ok){const body=await response.json().catch(()=>({}));throw new Error(body.error??("Request failed ("+response.status+")"));}
  if(response.status===204)return undefined as T;
  return response.json() as Promise<T>;
}
export const api={
  me:()=>request<{administrator:Administrator}>("/api/v1/auth/me"),
  status:()=>request<PanelStatus>("/api/v1/status"),
  csrf:()=>request<{csrf_token:string}>("/api/v1/auth/csrf"),
  login:(username:string,password:string)=>request<LoginResponse>("/api/v1/auth/login",{method:"POST",body:JSON.stringify({username,password})}),
  logout:(csrf:string)=>request<void>("/api/v1/auth/logout",{method:"POST",headers:{"X-CSRF-Token":csrf}}),
};
