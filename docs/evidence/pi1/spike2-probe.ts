import fs from 'node:fs';
import net from 'node:net';
export default function(pi:any,ctx:any) {
const LOG='/home/dev/tmp/pi1-spike2/events.log';
const A='/home/dev/tmp/pi1-spike2/A'; const B='/home/dev/tmp/pi1-spike2/B';
function record(event:string, extra:any={}) { let sid; try { sid=ctx.sessionManager.getSessionId(); } catch {};
  fs.appendFileSync(LOG, JSON.stringify({event,at:new Date().toISOString(),pid:process.pid,sessionId:sid,...extra})+'\n'); }
const events=['session_start','session_shutdown','before_agent_start','agent_start','agent_end','agent_settled','turn_start','turn_end','message_start','message_end','input','context','tool_call','tool_result','model_select','resources_discover'];
for(const e of events) pi.on(e as any,(x:any)=>{const m=x?.message; record(e,{reason:x?.reason,role:m?.role,text:typeof m?.content==='string'?m.content.slice(0,40):undefined,content:typeof m?.content==='string'?m.content.slice(0,40):undefined});});
pi.on('session_start',()=>{
 process.env.ANJIR_PROBE='1';
 const stale='/home/dev/tmp/pi1-spike2/stale.sock'; try { fs.writeFileSync(stale,''); fs.unlinkSync(stale); const s=net.createServer(); s.listen(stale,()=>{record('socket_listen_after_unlink',{ok:true});s.close(()=>{try{fs.unlinkSync(stale)}catch{}})}); } catch(e:any){record('socket_error',{code:e.code,message:e.message});}
 let doneA=false,doneB=false; const timer=setInterval(()=>{
  if(!doneA&&fs.existsSync(A)){doneA=true;fs.unlinkSync(A);record('trigger_A');pi.sendUserMessage('Reply exactly A.');}
  if(!doneB&&fs.existsSync(B)){doneB=true;fs.unlinkSync(B);record('trigger_B');pi.sendUserMessage('Reply exactly B.',{deliverAs:'followUp'});}
 },40);
 pi.on('session_shutdown',()=>clearInterval(timer));
});
}
