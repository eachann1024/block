import {serve,callHost} from "/runtime/block-sdk.js";
serve((method,p)=>{
  if (method==="plugin.initialize") return {ready:true};
  if (method==="plugin.shutdown") return {ok:true};
  if (!((method==="plugin.inline_action" && p.view_id==="plot") ||
        (method==="plugin.viewer_action" && p.viewer_id==="graph"))) return {};
  const emit=event=>callHost("host.inline.emit",{instance_id:p.instance_id,event});
  if (p.action==="check") {emit("ready");return {ok:true,probe:p.payload.probe};}
  if (p.action!=="sample") return {};
  const {a,b}=p.payload;
  if (![a,b].every(n=>Number.isFinite(n)&&Math.abs(n)<=8)) throw Error("Invalid coefficients");
  emit("sampling");
  return {values:Array.from({length:81},(_,i)=>a*(i/4-10)+b)};
});
