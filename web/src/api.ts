export type Administrator={id:string;username:string;role:string};
export type PanelStatus={name:string;status:string;release:string;database:string;timestamp:string;capabilities:Record<string,boolean>};
export type XrayClient={id:string;email:string;flow?:string};
export type XrayInbound={id:string;tag:string;port:number;transport:string;security:string;enabled:boolean;created_at:string;updated_at:string;clients:XrayClient[]};
export type ServiceAccount={id:string;username:string;display_name:string|null;enabled:boolean;expires_at:string|null;quota_bytes:number|null;used_bytes:number;created_at:string;updated_at:string;online?:boolean|null;upload_bytes_per_second?:number|null;download_bytes_per_second?:number|null};
export type XrayAccountBinding={account_id:string;inbound_id:string;client_email:string;enabled:boolean;created_at:string};
export type XrayInboundCreate={
  tag:string;listen?:string;port:number;security:"tls"|"reality";transport:"raw"|"ws"|"grpc";
  path?:string;host?:string;service_name?:string;clients:{id:string;email:string;flow?:string}[];
  certificate?:string;private_key?:string;reality_dest?:string;server_names?:string[];reality_key?:string;short_ids?:string[];
};
export type DashboardData={
  accounts:{total:number;online:number|null;expired:number};
  telemetry:{
    hostname:string;os:string;cpu_percent:number;
    memory_total_bytes:number;memory_used_bytes:number;memory_percent:number;
    disk_total_bytes:number;disk_used_bytes:number;disk_percent:number;
    network_rx_bytes:number;network_tx_bytes:number;uptime_seconds?:number;
    public_ip?:string;city?:string;country?:string;country_code?:string;collected_at:string;
  };
};
type LoginResponse={administrator:Administrator;csrf_token:string};

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(message: string, status: number, code: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

const apiBase=import.meta.env.BASE_URL.endsWith("/")?import.meta.env.BASE_URL:import.meta.env.BASE_URL+"/";
function endpoint(path:string){return apiBase+path.replace(/^\/+/,"");}

async function request<T>(path:string,init?:RequestInit):Promise<T>{
  const headers=new Headers(init?.headers);
  if(!headers.has("Content-Type") && init?.body)headers.set("Content-Type","application/json");
  let response: Response;
  try {
    response=await fetch(endpoint(path),{...init,credentials:"same-origin",headers,signal:init?.signal ?? AbortSignal.timeout(20000)});
  } catch(error) {
    if(error instanceof DOMException && error.name==="TimeoutError") {
      throw new ApiError("request_timeout",0,"request_timeout");
    }
    throw new ApiError("network_error",0,"network_error");
  }

  if(!response.ok){
    const body=await response.json().catch(()=>({})) as {error?:unknown;message?:unknown};
    const code=typeof body.error==="string"?body.error:
      response.status>=500?"server_error": "http_error";
    throw new ApiError(code,response.status,code);
  }
  if(response.status===204)return undefined as T;
  try {
    return await response.json() as T;
  } catch {
    throw new ApiError("invalid_server_response",response.status,"invalid_server_response");
  }
}

async function fetchPanelStatus(): Promise<PanelStatus> {
  const value = await request<unknown>("/api/v1/status");
  if (!value || typeof value !== "object") {
    throw new ApiError("invalid_server_response", 200, "invalid_server_response");
  }
  const candidate = value as Record<string, unknown>;
  const capabilities = candidate.capabilities;
  const validCapabilities = capabilities !== null && typeof capabilities === "object" &&
    !Array.isArray(capabilities) &&
    Object.values(capabilities).every(item => typeof item === "boolean");
  if (
    typeof candidate.name !== "string" ||
    typeof candidate.status !== "string" ||
    typeof candidate.release !== "string" ||
    typeof candidate.database !== "string" ||
    typeof candidate.timestamp !== "string" ||
    Number.isNaN(Date.parse(candidate.timestamp)) ||
    !validCapabilities
  ) {
    throw new ApiError("invalid_server_response", 200, "invalid_server_response");
  }
  return candidate as unknown as PanelStatus;
}

export const api={
  me:()=>request<{administrator:Administrator}>("/api/v1/auth/me"),
  status:fetchPanelStatus,
  dashboard:()=>request<DashboardData>("/api/v1/dashboard"),
  csrf:()=>request<{csrf_token:string}>("/api/v1/auth/csrf"),
  login:(username:string,password:string)=>request<LoginResponse>("/api/v1/auth/login",{method:"POST",body:JSON.stringify({username,password})}),
  logout:(csrf:string)=>request<void>("/api/v1/auth/logout",{method:"POST",headers:{"X-CSRF-Token":csrf}}),
  accounts:()=>request<{accounts:ServiceAccount[]}>("/api/v1/accounts"),
  createAccount:(csrf:string,body:{username:string;display_name?:string;expires_at?:string|null;quota_bytes?:number|null})=>request<{account:ServiceAccount}>("/api/v1/accounts",{method:"POST",headers:{"X-CSRF-Token":csrf},body:JSON.stringify(body)}),
  updateAccount:(id:string,csrf:string,body:{enabled?:boolean;expires_at?:string|null;quota_bytes?:number|null;display_name?:string})=>request<{account:ServiceAccount}>("/api/v1/accounts/"+encodeURIComponent(id),{method:"PATCH",headers:{"X-CSRF-Token":csrf},body:JSON.stringify(body)}),
  renewAccount:(id:string,csrf:string,expires_at:string)=>request<{account:ServiceAccount}>("/api/v1/accounts/"+encodeURIComponent(id)+"/renew",{method:"POST",headers:{"X-CSRF-Token":csrf},body:JSON.stringify({expires_at})}),
  bindXrayAccount:(id:string,csrf:string,inbound_id:string)=>request<{binding:XrayAccountBinding;client_id:string}>("/api/v1/accounts/"+encodeURIComponent(id)+"/xray",{method:"POST",headers:{"X-CSRF-Token":csrf},body:JSON.stringify({inbound_id})}),
  xrayInbounds:()=>request<{inbounds:XrayInbound[]}>("/api/v1/protocols/xray/inbounds"),
  createXrayInbound:(csrf:string,body:XrayInboundCreate)=>request<{inbound:XrayInbound}>("/api/v1/protocols/xray/inbounds",{method:"POST",headers:{"X-CSRF-Token":csrf},body:JSON.stringify(body)}),
  deleteXrayInbound:(id:string,csrf:string)=>request<void>("/api/v1/protocols/xray/inbounds/"+encodeURIComponent(id),{method:"DELETE",headers:{"X-CSRF-Token":csrf}}),
  addXrayClient:(id:string,csrf:string,body:XrayClient)=>request<{clients:XrayClient[]}>("/api/v1/protocols/xray/inbounds/"+encodeURIComponent(id)+"/clients",{method:"POST",headers:{"X-CSRF-Token":csrf},body:JSON.stringify(body)}),
  deleteXrayClient:(id:string,clientID:string,csrf:string)=>request<void>("/api/v1/protocols/xray/inbounds/"+encodeURIComponent(id)+"/clients/"+encodeURIComponent(clientID),{method:"DELETE",headers:{"X-CSRF-Token":csrf}}),
};
