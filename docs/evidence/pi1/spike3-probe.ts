import fs from 'node:fs';
const LOG='/home/dev/tmp/pi1-spike3/events.log';
const PLAN='/home/dev/tmp/pi1-spike3/plan.json';
function contentInfo(m:any) {
  const c=m?.content;
  return {contentType:typeof c, blockTypes:Array.isArray(c)?c.map((b:any)=>b?.type):undefined,
    text:typeof c==='string'?c:Array.isArray(c)?c.filter((b:any)=>b?.type==='text').map((b:any)=>b.text ?? '').join(''):undefined};
}
export default function(pi:any) {
  let extCtx:any; let plan:any={}; try { plan=JSON.parse(fs.readFileSync(PLAN,'utf8')); } catch {}
  function record(event:string, extra:any={}) { let sid:any, sf:any; try { sid=extCtx?.sessionManager.getSessionId(); sf=extCtx?.sessionManager.getSessionFile(); } catch {};
    fs.appendFileSync(LOG,JSON.stringify({event,at:new Date().toISOString(),pid:process.pid,sessionId:sid,sessionFile:sf,...extra})+'\n'); }
  for (const name of ['turn_start','agent_start','agent_end','agent_settled']) pi.on(name as any,(e:any)=>record(name,{aborted:e?.aborted}));
  pi.on('session_start',(e:any,c:any)=>{extCtx=c; record('session_start',{reason:e.reason,mode:c.mode,hasUI:c.hasUI}); if(plan.probe==='1') setTimeout(()=>{record('send',{text:'Reply exactly IDLE-1.'});pi.sendUserMessage('Reply exactly IDLE-1.');},200); else if(plan.base) setTimeout(()=>{record('send',{text:plan.base});pi.sendUserMessage(plan.base);},200);});
  pi.on('session_shutdown',(e:any)=>record('session_shutdown',{reason:e.reason}));
  pi.on('input',(e:any)=>record('input',{text:e.text,source:e.source,streamingBehavior:e.streamingBehavior}));
  for (const name of ['message_start','message_end']) pi.on(name as any,(e:any)=>record(name,{role:e.message?.role,...contentInfo(e.message)}));
  pi.on('tool_execution_start',(e:any)=>{record('tool_execution_start',{toolName:e.toolName,args:e.args});
    if(plan.messages && e.toolName==='bash' && String(e.args?.command||'').includes('sleep 20') && !plan.sent) { plan.sent=true; fs.writeFileSync(PLAN,JSON.stringify(plan)); setTimeout(()=>{for(const message of plan.messages){record('send',{text:message,deliverAs:'followUp'});pi.sendUserMessage(message,{deliverAs:'followUp'});}},150); }
  });
}
