package home

const _inlineSiteIconRefreshScript = `(function(){
function refreshSiteIcons(){
var repairKeyPrefix="superflare.site-icon.primary-favicon:";
var fallbackNodes=Array.prototype.slice.call(document.querySelectorAll("img[data-site-icon-fallback-src]"));
function needsDirectRepair(img){
if(!img.hasAttribute("data-site-icon-direct")){return false;}
var src=img.getAttribute("src");if(!src){return false;}
try{if(window.localStorage.getItem(repairKeyPrefix+src)==="1"){return false;}}catch(error){}
// A successful network load already consulted the current server cache.
if(img.complete&&img.naturalWidth>0&&window.performance&&typeof window.performance.getEntriesByName==="function"){
try{var resources=window.performance.getEntriesByName(img.currentSrc||img.src);var resource=resources[resources.length-1];if(resource&&resource.transferSize>0){markSourceRepaired(src);return false;}}catch(error){}
}
return true;
}
function markSourceRepaired(src){try{window.localStorage.setItem(repairKeyPrefix+src,"1");}catch(error){}}
fallbackNodes.forEach(function(img){function useFallback(){var fallback=img.dataset.siteIconFallbackSrc;if(!fallback||img.dataset.siteIconFallbackDone==="1"){return;}img.dataset.siteIconFallbackDone="1";img.removeAttribute("data-site-icon-direct");img.src=fallback;}img.addEventListener("error",useFallback,{once:true});if(img.complete&&img.naturalWidth===0){useFallback();}});
var nodes=Array.prototype.slice.call(document.querySelectorAll("[data-site-icon-src]"));
fallbackNodes.forEach(function(img){if(img.hasAttribute("data-site-icon-direct")&&(!img.complete||needsDirectRepair(img))){nodes.push(img);}});
var submenuImages=Array.prototype.slice.call(document.querySelectorAll(".application-subdirectory-modal img,details img")).reverse();
if((!nodes.length&&!submenuImages.length)||!window.fetch||!window.URL||!URL.createObjectURL){return;}
var groups=new Map();
nodes.forEach(function(node){var src=node.dataset.siteIconSrc||node.getAttribute("src");if(!src){return;}var group=groups.get(src);if(group){group.push(node);}else{groups.set(src,[node]);}});
var objectUrls=[];
var hidden=false;
var requestController=window.AbortController?new window.AbortController():null;
var origins=new Map();var shown=new Set();
function cancelOrigin(group){
var attempt=origins.get(group);if(!attempt){return;}
origins.delete(group);window.clearTimeout(attempt.timer);
if(attempt.probe){attempt.probe.removeAttribute("src");}
}
function cancelPendingOrigin(group){
var attempt=origins.get(group);
if(attempt&&!attempt.probe){cancelOrigin(group);}
}
function showIcon(group,url){
shown.add(group);
group.forEach(function(node){
var img=node.tagName==="IMG"?node:document.createElement("img");
if(img!==node){img.loading="lazy";img.decoding="async";img.alt="";}
if(isSubmenu(node)){img.loading="eager";}
img.referrerPolicy="no-referrer";img.src=url;img.dataset.siteIconDone="1";
if(img!==node){node.replaceWith(img);}
});
}
// Give the proxy a head start. Only visible, server-approved sites may race it.
function scheduleOrigin(group,source){
if(!group.some(function(node){return node.dataset.siteIconOrigin==="1";})){return;}
var url=new URL(source);
if(url.protocol!=="https:"||url.origin===window.location.origin||url.username||url.password||url.pathname!=="/favicon.ico"||url.search||url.hash||/^[\d.]+$/.test(url.hostname)){return;}
var attempt={};origins.set(group,attempt);
attempt.timer=window.setTimeout(function(){
if(hidden||document.hidden||!group.some(function(node){return node.dataset.siteIconOrigin==="1"&&inViewport(node,0);})){origins.delete(group);return;}
var probe=attempt.probe=new Image();probe.referrerPolicy="no-referrer";
function apply(){if(!hidden&&origins.delete(group)){showIcon(group,source);}}
function discard(){origins.delete(group);}
if(typeof probe.decode==="function"){probe.src=source;probe.decode().then(apply,discard);}
else{probe.onload=apply;probe.onerror=discard;probe.src=source;}
},400);
}
function displayIcon(group,src,blob){
if(!blob||hidden||shown.has(group)){return Promise.resolve();}
return new Promise(function(resolve){
var objectUrl=URL.createObjectURL(blob);var probe=new Image();var settled=false;
function apply(){if(settled){return;}if(hidden||shown.has(group)){discard();return;}settled=true;cancelOrigin(group);objectUrls.push(objectUrl);showIcon(group,objectUrl);markSourceRepaired(src);resolve();}
function discard(){if(settled){return;}settled=true;URL.revokeObjectURL(objectUrl);resolve();}
if(typeof probe.decode==="function"){probe.src=objectUrl;probe.decode().then(apply,discard);}else{probe.onload=apply;probe.onerror=discard;probe.src=objectUrl;}
});
}
function reloadDirect(group,src,background){
return fetch(src,{cache:"reload",signal:requestController?requestController.signal:undefined,priority:background?"low":"auto"}).then(function(res){if(!res.ok||res.headers.get("X-SuperFlare-Site-Icon")!=="cached"){return null;}return res.blob();}).then(function(blob){return displayIcon(group,src,blob);}).catch(function(){});
}
function loadDirect(group,src,background){
if(hidden||shown.has(group)){return Promise.resolve();}
var direct=group.filter(function(node){return node.hasAttribute("data-site-icon-direct");});
if(!direct.length){return reloadDirect(group,src,background).then(function(){cancelPendingOrigin(group);});}
var img=direct.find(function(node){return node.complete&&node.naturalWidth>0;})||direct.find(nearViewport)||direct[0];
return loadImage(img,background).then(function(){
if(hidden||shown.has(group)){return;}
if(img.dataset.siteIconFallbackDone==="1"){cancelPendingOrigin(group);}else{cancelOrigin(group);}
if(needsDirectRepair(img)){return reloadDirect(group,src,background);}
});
}
function loadImage(img,background){
if(img.complete){return Promise.resolve();}
return new Promise(function(resolve){
var settled=false;
function finish(){if(settled){return;}settled=true;img.removeEventListener("load",finish);img.removeEventListener("error",finish);if(requestController){requestController.signal.removeEventListener("abort",finish);}resolve();}
img.addEventListener("load",finish,{once:true});img.addEventListener("error",finish,{once:true});
if(requestController){requestController.signal.addEventListener("abort",finish,{once:true});}
if(background){img.fetchPriority="low";}img.loading="eager";
if(img.complete){finish();}
});
}
function loadStream(entries,background){
var pending=new Map(entries);
var recovery=[];
function applyRecord(line){
try{
var record=JSON.parse(line);var item=pending.get(record.source);if(!item){return;}
// A source-only result is a completed failure. Retrying it hits the server's cooldown.
if(shown.has(item.group)||(!record.data&&!record.contentType)){pending.delete(record.source);cancelPendingOrigin(item.group);return;}
if(!record.data||!record.contentType||record.contentType.indexOf("image/")!==0){return;}
var binary=atob(record.data);var bytes=new Uint8Array(binary.length);
for(var i=0;i<binary.length;i++){bytes[i]=binary.charCodeAt(i);}
pending.delete(record.source);
recovery.push(displayIcon(item.group,item.src,new Blob([bytes],{type:record.contentType})));
}catch(error){}
}
return fetch("/assets/site-icons/stream",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({sources:Array.from(pending.keys())}),signal:requestController?requestController.signal:undefined,priority:background?"low":"auto"}).then(async function(res){
if(!res.ok||!res.body||!res.body.getReader){throw new Error("Icon stream unavailable");}
var reader=res.body.getReader();var decoder=new TextDecoder();var buffer="";
try{
while(true){
var chunk=await reader.read();buffer+=decoder.decode(chunk.value||new Uint8Array(),{stream:!chunk.done});
var lines=buffer.split("\n");buffer=lines.pop();lines.forEach(applyRecord);
if(chunk.done){if(buffer.trim()){applyRecord(buffer);}break;}
}
}finally{reader.releaseLock();}
if(pending.size){throw new Error("Incomplete icon stream");}
}).catch(function(){if(!hidden){pending.forEach(function(item){recovery.push(loadDirect(item.group,item.src,background));});}}).then(function(){return Promise.all(recovery);});
}
function loadGroups(entries,background){
var streaming=[];
var requests=[];
entries.forEach(function(entry){
var src=entry[0];var group=entry[1];
// A lazy image may have failed after grouping but before it entered the viewport.
if(group.every(function(node){return node.dataset.siteIconFallbackDone==="1";})){return;}
try{
var proxyURL=new URL(src,window.location.href);var source=proxyURL.searchParams.get("src");
if(proxyURL.origin===window.location.origin&&proxyURL.pathname==="/assets/site-icons"&&source&&/^https?:\/\//i.test(source)){
if(!background){scheduleOrigin(group,source);}
if(window.ReadableStream&&window.TextDecoder&&group.some(function(node){return node.hasAttribute("data-site-icon-src");})){
streaming.push([source,{group:group,src:src}]);return;
}
}
}catch(error){}
requests.push(loadDirect(group,src,background));
});
for(var offset=0;offset<streaming.length;offset+=128){requests.push(loadStream(streaming.slice(offset,offset+128),background));}
return Promise.all(requests);
}
var waiting=new Map(groups);var ready=new Map();var sourceByNode=new Map();var observer=null;var flushScheduled=false;
// Visible requests and image decoding take precedence over submenu prefetch.
var foregroundLoads=0;var pendingImages=new Set();var trackedImages=new Set();var preloadScheduled=false;var preloading=false;
function isSubmenu(node){return node.closest("details")||node.closest(".application-subdirectory-modal");}
function isAvailable(node){
if(!node.isConnected||node.closest("details:not([open])")){return false;}
var modal=node.closest(".application-subdirectory-modal");
return !modal||window.location.hash==="#"+modal.id;
}
function nearViewport(node){return inViewport(node,160);}
function inViewport(node,margin){
if(!isAvailable(node)){return false;}
var rect=node.getBoundingClientRect();
return rect.width>0&&rect.height>0&&rect.bottom>-margin&&rect.top<window.innerHeight+margin&&rect.right>-margin&&rect.left<window.innerWidth+margin;
}
function queueSource(src){
var group=waiting.get(src);if(!group||hidden){return;}
waiting.delete(src);ready.set(src,group);
if(observer){group.forEach(function(node){observer.unobserve(node);});}
if(flushScheduled){return;}flushScheduled=true;
Promise.resolve().then(function(){flushScheduled=false;if(hidden){return;}var entries=Array.from(ready.entries());ready.clear();foregroundLoads++;loadGroups(entries).then(finishForeground,finishForeground);});
}
function finishForeground(){foregroundLoads--;schedulePreload();}
function forgetImage(img){pendingImages.delete(img);if(observer&&!sourceByNode.has(img)){observer.unobserve(img);}}
function trackImage(img){
if(img.complete||!img.isConnected){forgetImage(img);return;}
if(trackedImages.has(img)||!nearViewport(img)){return;}
trackedImages.add(img);foregroundLoads++;
var settled=false;
function finish(){if(settled){return;}settled=true;img.removeEventListener("load",finish);img.removeEventListener("error",finish);trackedImages.delete(img);forgetImage(img);finishForeground();}
img.addEventListener("load",finish,{once:true});img.addEventListener("error",finish,{once:true});
if(img.complete){finish();}
}
function trackVisibleImages(){
pendingImages.forEach(trackImage);
}
function schedulePreload(){
if(hidden||preloadScheduled||preloading||foregroundLoads||flushScheduled||ready.size){return;}
if(!submenuImages.length&&!Array.from(waiting.values()).some(function(group){return group.some(isSubmenu);})){return;}
preloadScheduled=true;
function run(){preloadScheduled=false;if(hidden||preloading||foregroundLoads||flushScheduled||ready.size){return;}preloadSubmenus();}
if(window.requestIdleCallback){window.requestIdleCallback(run,{timeout:1000});}else{window.setTimeout(run,0);}
}
function preloadSubmenus(){
var entries=[];
waiting.forEach(function(group,src){
if(entries.length>=8||!group.some(isSubmenu)){return;}
waiting.delete(src);if(observer){group.forEach(function(node){observer.unobserve(node);});}entries.push([src,group]);
});
var requests=[];
while(submenuImages.length&&entries.length+requests.length<8){
var img=submenuImages.pop();
if(img.isConnected&&!img.complete&&!sourceByNode.has(img)){requests.push(loadImage(img,true));}
}
if(entries.length){requests.push(loadGroups(entries,true));}
if(!requests.length){return;}
preloading=true;
function finish(){preloading=false;schedulePreload();}
Promise.all(requests).then(finish,finish);
}
function scanVisible(initial){
if(hidden){return;}
if(initial||!observer){trackVisibleImages();}
waiting.forEach(function(group,src){if((initial||!observer||group.some(isSubmenu))&&group.some(nearViewport)){queueSource(src);}});
schedulePreload();
}
var scanScheduled=false;
function scheduleScan(){
if(scanScheduled||hidden){return;}scanScheduled=true;
window.requestAnimationFrame(function(){scanScheduled=false;scanVisible();});
}
if(window.IntersectionObserver){
observer=new window.IntersectionObserver(function(entries){entries.forEach(function(entry){if(!entry.isIntersecting||!isAvailable(entry.target)){return;}var src=sourceByNode.get(entry.target);if(src){queueSource(src);}else{trackImage(entry.target);}});},{rootMargin:"160px"});
}
groups.forEach(function(group,src){
group.forEach(function(node){sourceByNode.set(node,src);if(observer){observer.observe(node);}});
});
Array.prototype.slice.call(document.querySelectorAll("img")).forEach(function(img){if(!img.complete){pendingImages.add(img);if(observer&&!sourceByNode.has(img)){observer.observe(img);}}});
scanVisible(true);
if(!observer){window.addEventListener("scroll",scheduleScan,{passive:true,capture:true});window.addEventListener("resize",scheduleScan,{passive:true});}
document.addEventListener("toggle",scheduleScan,true);
window.addEventListener("hashchange",scheduleScan);
window.addEventListener("pageshow",scheduleScan);
window.addEventListener("pagehide",function(event){if(event.persisted){return;}hidden=true;origins.forEach(function(_,group){cancelOrigin(group);});if(requestController){requestController.abort();}if(observer){observer.disconnect();}objectUrls.forEach(function(objectUrl){URL.revokeObjectURL(objectUrl);});});
}
if(document.readyState==="loading"){document.addEventListener("DOMContentLoaded",refreshSiteIcons,{once:true});}else{refreshSiteIcons();}
}());`
