// Runs the Go and the Rust message bus side by side and compares every answer.
// node compare.mjs <go binary> <rust binary> <repo>/apps/ui/package.json (needs pnpm install)
import {spawn} from 'child_process';import fs from 'fs';import http from 'http';import crypto from 'crypto';import {createRequire} from 'module';
delete globalThis.WebSocket;const req=createRequire(process.argv[4]);const ioClient=req('socket.io-client');
const WS=createRequire(req.resolve('socket.io-client'))('engine.io-client')&&createRequire(createRequire(req.resolve('socket.io-client')).resolve('engine.io-client'))('ws');
const sleep=ms=>new Promise(r=>setTimeout(r,ms));
const {publicKey,privateKey}=crypto.generateKeyPairSync('ec',{namedCurve:'P-256'});const jwk=publicKey.export({format:'jwk'});
const b=o=>Buffer.from(JSON.stringify(o)).toString('base64url');
const jwt=(c,alg='ES256')=>{const s=b({alg,typ:'JWT'})+'.'+b(c);return s+'.'+crypto.sign('sha256',Buffer.from(s),{key:privateKey,dsaEncoding:'ieee-p1363'}).toString('base64url')};
const now=Math.floor(Date.now()/1000);
const jwks=http.createServer((q,r)=>r.end(JSON.stringify({keys:[jwk]}))).listen(0,'127.0.0.1');await sleep(50);
const routes={};
async function start(name,bin){const d=fs.mkdtempSync('/tmp/cmp/'+name+'-');for(const x of['r','d/auth','l'])fs.mkdirSync(d+'/'+x,{recursive:true});
 fs.writeFileSync(d+'/c',`[common]\nRuntimePath=${d}/r\n[app]\nLogPath=${d}/l\nLogSaveName=message-bus\nLogFileExt=log\nDBPath=${d}/d\n`);
 fs.writeFileSync(d+'/r/user-service.url','http://127.0.0.1:'+jwks.address().port);
 fs.writeFileSync(d+'/d/auth/user-roles.json','{"users":{"1":"owner","2":"member"}}');fs.writeFileSync(d+'/d/auth/token-revocations.json',`{"users":{},"sessions":{"gone":${now+999}}}`);
 routes[name]=[];const gw=http.createServer((q,r)=>{let s='';q.on('data',c=>s+=c).on('end',()=>{routes[name].push([q.method,q.url,q.headers['x-6dainas-service-token']?.length,JSON.parse(s).path]);r.statusCode=201;r.end()})}).listen(0,'127.0.0.1');await sleep(30);
 fs.writeFileSync(d+'/r/management.url','http://127.0.0.1:'+gw.address().port);
 const out=fs.openSync(d+'/out','w');const p=spawn(bin,['-c',d+'/c'],{env:{...process.env,TZ:'Asia/Kolkata',SIXDAINAS_RUNTIME_DIR:d+'/r',SIXDAINAS_DATA_DIR:d+'/d'},stdio:['ignore',out,out]});
 const exit=new Promise(r=>p.on('exit',c=>r(c)));
 for(let i=0;i<100&&!fs.existsSync(d+'/r/message-bus.url');i++)await sleep(20);await sleep(100);
 return{name,d,p,exit,url:fs.readFileSync(d+'/r/message-bus.url','utf8'),token:fs.readFileSync(d+'/r/service-token','utf8')}}
const S=[await start('go',process.argv[2]),await start('rs',process.argv[3])];
const call=(s,m,path,body,h={},sock)=>new Promise((ok,no)=>{const u=new URL(s.url);const q=http.request({...(sock?{socketPath:s.d+'/r/message-bus.sock'}:{host:u.hostname,port:u.port}),method:m,path,headers:{...(body!==undefined?{'content-type':'application/json'}:{}),...h}},r=>{let t='';r.on('data',c=>t+=c).on('end',()=>ok({status:r.statusCode,type:(r.headers['content-type']||'').toLowerCase(),text:t}))});q.on('error',no);q.on('upgrade',(r,so)=>{so.destroy();ok({status:101,type:'',text:''})});q.end(body)});
let bad=0,n=0;const norm=t=>{try{return JSON.stringify(sortK(JSON.parse(t)))}catch{return t}};
const sortK=v=>Array.isArray(v)?v.map(sortK):v&&typeof v=='object'?Object.fromEntries(Object.keys(v).sort().map(k=>[k,k=='uuid'?'U'+v[k].length+v[k][14]:/^timestamp$/i.test(k)?(typeof v[k]=='string'?'T'+v[k].length+v[k].slice(-6):'N'+String(v[k]).length):sortK(v[k])])):v;
const check=(what,a,b2)=>{n++;if(a!==b2){bad++;console.log('DIFF',what,'\n  go:',a?.slice?.(0,300)??a,'\n  rs:',b2?.slice?.(0,300)??b2)}};
async function both(what,m,path,body,h,sock,statusOnly){const r=await Promise.all(S.map(s=>call(s,m,path,body,typeof h=='function'?h(s):{'x-6dainas-service-token':s.token,...h},sock)));
 const f=r=>r.status+' '+(statusOnly||r.status>=400?'':r.type.replace(/ /g,'')+' '+norm(r.text));check(what,f(r[0]),f(r[1]));if(r[0].status>=400)errs.push([what,r[0].status,norm(r[0].text).slice(0,90),norm(r[1].text).slice(0,90)]);return r}
const errs=[];const M='/v2/message_bus';const J=JSON.stringify;
const T=(s,n,p=[])=>({sourceID:s,name:n,propertyTypeList:p.map(name=>({name}))});
for(const k of['event','action']){
 await both(k+' list empty','GET',`${M}/${k}_type`);
 await both(k+' register','POST',`${M}/${k}_type`,J([T('s','s:b',['z','a','m']),T('s','s:a'),T('t x','n/1',['q'])]));
 await both(k+' register again','POST',`${M}/${k}_type`,J([{...T('s','s:b',['k','a']),extra:1}]));
 await both(k+' list','GET',`${M}/${k}_type`);
 for(const x of['s','nope','t%20x'])await both(k+' source '+x,'GET',`${M}/${k}_type/${x}`);
 for(const x of['s/s:b','s/s%3Ab','s/s:a','s/no','t%20x/n%2F1'])await both(k+' one '+x,'GET',`${M}/${k}_type/${x}`);
 for(const[w,bd,h]of[['empty',''],['object','{}'],['null','null'],['garbage','{'],['missing name','[{"sourceID":"s","propertyTypeList":[]}]'],['missing list','[{"sourceID":"s","name":"q"}]'],['wrong type','[{"sourceID":1,"name":"q","propertyTypeList":[]}]'],['empty list','[]'],['text type','[]',{'content-type':'text/plain'}],['charset','[]',{'content-type':'application/json; charset=utf-8'}]])await both(k+' bad register '+w,'POST',`${M}/${k}_type`,bd,h);
 for(const[w,bd]of[['ok','{"b":"1","a":"தமிழ் <b>&😀"}'],['empty','{}'],['number','{"a":1}'],['null value','{"a":null}'],['null','null'],['array','[]'],['garbage','x'],['nothing','']])await both(k+' publish '+w,'POST',`${M}/${k}/s/s:b`,bd);
 await both(k+' publish unregistered','POST',`${M}/${k}/new/thing`,'{"a":"b"}');
 await both(k+' publish encoded','POST',`${M}/${k}/t%20x/n%2F1`,'{}');
 await both(k+' delete type','DELETE',`${M}/${k}_type`);await both(k+' put','PUT',`${M}/${k}/s`);
 await both(k+' ws without upgrade','GET',`${M}/${k}/s`);
 await both(k+' publish on socket','POST',`http://unix${M}/${k}/s/s:b`.replace('http://unix',''),'{"a":"b"}',()=>({}),true);}
await both('cards','GET',`${M}/ysk`);
const card=(id,x={})=>J({'card:body':J({id,cardType:'task',renderType:'task',content:{titleIcon:'i',titleText:'த<',bodyProgress:{label:'x',progress:5},...x}})});
await both('card upsert','POST',`${M}/event/ysk/ysk:card:upsert`,card('task:1'));await both('short','POST',`${M}/event/ysk/ysk:card:upsert`,J({'card:body':J({id:'sn',cardType:'short-notice'})}));
await both('bad card','POST',`${M}/event/ysk/ysk:card:upsert`,J({'card:body':'{'}));await sleep(1100);
await both('card upsert 2','POST',`${M}/event/ysk/ysk:card:upsert`,card('task:2',{bodyList:[{icon:'a',description:'b',rightText:'c'}],bodyProgress:undefined}));await sleep(100);
await both('cards after','GET',`${M}/ysk`);await both('card delete','DELETE',`${M}/ysk/task:1`);await both('card delete event','POST',`${M}/event/ysk/ysk:card:delete`,J({'card:id':'long-notice:disk'}));await sleep(100);await both('cards after delete','GET',`${M}/ysk`);
for(const[m,p]of[['GET',M],['GET',M+'/'],['GET',M+'/nope'],['GET','/v2/other'],['GET','/doc/v2/message_bus'],['GET','/doc/v2/message_bus/openapi.yaml'],['GET',M+'/event_type/'],['GET',M+'/event'],['DELETE',M+'/ysk/']])await both(m+' '+p,m,p);
// authentication
const c=(o={})=>({username:'a',id:1,iss:'casaos',exp:now+600,iat:now-5,nbf:now-5,...o});
const au=(w,t,m='GET',p=M+'/event_type',h={})=>both('auth '+w,m,p,undefined,()=>({...(t?{authorization:t}:{}),...h}),false,true);
const exp={};for(const[w,t,...r]of[['owner',jwt(c())],['member',jwt(c({id:2}))],['unknown',jwt(c({id:9}))],['refresh',jwt(c({iss:'refresh'}))],['browser in header',jwt(c({iss:'browser'}))],['expired',jwt(c({exp:now-1}))],['future nbf',jwt(c({nbf:now+99}))],['future iat',jwt(c({iat:now+99}))],['logged out',jwt(c({jti:'0.gone'}))],['bad jti',jwt(c({jti:'x.y'}))],['bearer','Bearer '+jwt(c())],['garbage','x'],['tampered',jwt(c({id:2})).replace(/\.[^.]+\./,'.'+b(c())+'.')],['alg none',b({alg:'none'})+'.'+b(c())+'.'],['none',''],
 ['forwarded service token','','GET',M+'/event_type',s=>0],['host unix','','GET',M+'/event_type',{host:'unix'}],
 ['cookie ws',0,'GET',M+'/event/s',{cookie:'x=1; nas_session='+jwt(c({iss:'browser'})),connection:'Upgrade',upgrade:'websocket','sec-websocket-version':'13','sec-websocket-key':'dGhlIHNhbXBsZSBub25jZQ=='}],
 ['cookie sio',0,'GET',M+'/socket.io/?EIO=3&transport=polling',{cookie:'nas_session='+jwt(c({iss:'browser'}))}],['cookie access token',0,'GET',M+'/socket.io/?EIO=3&transport=polling',{cookie:'nas_session='+jwt(c())}],['cookie types',0,'GET',M+'/event_type',{cookie:'nas_session='+jwt(c({iss:'browser'}))}],['query token',0,'GET',M+'/socket.io/?EIO=3&transport=polling&token='+jwt(c())]]){const q=await au(w,t,...r.map(x=>typeof x=='function'?{}:x));exp[w]=q.map(x=>x.status).join('/')}
await both('auth service token behind proxy','GET',M+'/event_type',undefined,s=>({'x-6dainas-service-token':s.token,'x-forwarded-for':'192.168.1.5'}));
console.log('auth statuses go/rs',J(exp));
// websockets
async function ws(s,path){const w=new WS(s.url.replace('http','ws')+path,{headers:{'x-6dainas-service-token':s.token}});w.got=[];w.pings=0;w.on('message',(m,bin)=>w.got.push((Buffer.isBuffer(m)||bin?'bin ':'txt ')+norm(m.toString())));w.on('ping',()=>w.pings++);w.on('close',c=>w.closed=c);await new Promise((ok,no)=>{w.on('open',ok);w.on('unexpected-response',(q,r)=>{w.status=r.statusCode;ok()});w.on('error',()=>ok())});return w}
const W={};for(const s of S){W[s.name]=[await ws(s,M+'/event/s'),await ws(s,M+'/event/s?names=s:a&names=s%3Ab'),await ws(s,M+'/event/s?names=s:a'),await ws(s,M+'/event/s?names=s:a,s:b'),await ws(s,M+'/event/s?names=no'),await ws(s,M+'/event/none'),await ws(s,M+'/action/s'),await ws(s,M+'/action/none')]}
// the old UI's real socket.io client, over each transport
const IO={};for(const s of S){IO[s.name]={};for(const[t,tr]of[['ws',['websocket']],['poll',['polling']],['upgrade',['polling','websocket']]]){const k=ioClient(s.url,{path:M+'/socket.io/',transports:tr,forceNew:true,reconnection:false,extraHeaders:{'x-6dainas-service-token':s.token},transportOptions:{websocket:{extraHeaders:{'x-6dainas-service-token':s.token}},polling:{extraHeaders:{'x-6dainas-service-token':s.token}}}});k.got=[];k.on('s:a',m=>k.got.push('a '+norm(J(m))));k.on('s:b',m=>k.got.push('b '+norm(J(m))));k.on('disconnect',r=>k.gone=r);IO[s.name][t]=k;await new Promise((ok,no)=>{k.on('connect',ok);k.on('connect_error',e=>{console.log(s.name,t,'connect_error',e.message);ok()});setTimeout(ok,3000)})}}
await sleep(800);
for(let i=0;i<20;i++)for(const s of S)for(const k of['event','action'])await call(s,'POST',`${M}/${k}/s/s:${i%2?'a':'b'}`,J({i:''+i,t:'தமிழ் 😀'}),{'x-6dainas-service-token':s.token});
await sleep(600);
W.go.forEach((g,i)=>{const r=W.rs[i];check('ws '+i+' status',g.status,r.status);check('ws '+i,J(g.got),J(r.got));console.log('ws',i,'got',g.got.length,r.got.length,g.status??'')});
for(const t of['ws','poll','upgrade']){const g=IO.go[t],r=IO.rs[t];const so=a=>J([...a].sort());check('sio '+t,so(g.got),so(r.got));console.log('sio',t,'transport',g.io.engine.transport.name,r.io.engine.transport.name,'got',g.got.length,r.got.length,'rust in order',J(r.got.filter((_,i)=>i%2==0).map(x=>+x.match(/"i":"(\d+)"/)[1]))==J([...Array(20).keys()]))}
console.log('sample',IO.rs.poll.got[0]);
await sleep(process.env.LONG?65000:10500);console.log('pings',W.go[0].pings,W.rs[0].pings);check('sio alive',J(Object.values(IO.go).map(k=>k.connected)),J(Object.values(IO.rs).map(k=>k.connected)));
console.log('routes',J(routes.go),J(routes.rs));check('gateway routes',J(routes.go),J(routes.rs));
const modes=s=>['message-bus.url','message-bus.sock','service-token'].map(f=>(fs.statSync(s.d+'/r/'+f).mode&0o777).toString(8)).join();check('modes',modes(S[0]),modes(S[1]));
for(const s of S){const t=Date.now();s.p.kill('SIGTERM');const c=await s.exit;await sleep(100);console.log(s.name,'exit',c,Date.now()-t,'ms ws close code',W[s.name][0].closed)}
console.log('\nerror texts (go | rs):');for(const e of errs.slice(0,400))if(!e[0].startsWith('auth'))console.log(' ',e.join(' | '));
console.log(`\n${n} comparisons, ${bad} differ`);console.log(S.map(s=>s.d).join(' '));process.exit(0);
