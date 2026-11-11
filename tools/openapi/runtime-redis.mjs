import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdir, writeFile } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';
import { resolve } from 'node:path';
import { root, loadContract } from './check-contract.mjs';
import { createRuntimeRequest } from './runtime.mjs';

const origin=process.env.V2_RUNTIME_URL??'http://127.0.0.1:18083';
const container='marketplace-lab3-qa-cache-1';
const {spec}=await loadContract(resolve(root,'api/openapi.yaml'));
const steps=[];const commands=[];const request=createRuntimeRequest(spec,origin,steps);
function docker(args){commands.push(['docker',...args]);return execFileSync('docker',args,{encoding:'utf8'}).trim();}
let stopped=false;let failure;
try{
 const labels=JSON.parse(docker(['inspect','--format','{{json .Config.Labels}}',container]));
 assert.equal(labels['com.docker.compose.project'],'marketplace-lab3-qa');
 const email=`u1.${Date.now().toString(36)}@example.test`;
 await request('registerUser',201,{body:{email,password:'password1',full_name:'u1',role:'buyer'}});
 const token1=(await request('issueToken',201,{body:{email,password:'password1'}})).body.access_token;
 const token2=(await request('issueToken',201,{body:{email,password:'password1'}})).body.access_token;
 await request('revokeCurrentToken',204,{token:token1});
 await request('getCurrentUser',401,{token:token1});
 await request('getCurrentUser',200,{token:token2});
 const products=(await request('listProducts',200,{query:{limit:1}})).body;
 assert.ok(products.items.length,'an active fixture product is required');
 const productID=products.items[0].id;
 await request('getProduct',200,{path:{product_id:productID}});
 docker(['stop','--time','10',container]);stopped=true;
 // Authenticated access fails closed, but a guest catalog read falls back to PG.
 await request('getCurrentUser',500,{token:token2});
 await request('getProduct',200,{path:{product_id:productID}});
 docker(['start',container]);stopped=false;
 let healthy=false;
 for(let i=0;i<80;i++){
  if(docker(['inspect','--format','{{.State.Health.Status}}',container])==='healthy'){healthy=true;break;}
  await delay(500);
 }
 assert.ok(healthy,'dedicated Redis must recover healthy');
 await request('getCurrentUser',401,{token:token1});
 await request('getCurrentUser',200,{token:token2});
 const legacy=await fetch(new URL('/api/v1/users/me',origin),{headers:{Authorization:`Bearer ${token1}`},signal:AbortSignal.timeout(10000)});
 steps.push({operationId:'legacyGetCurrentUser',expectedStatus:200,actualStatus:legacy.status});
 assert.equal(legacy.status,200,'legacy intentionally ignores v2 revocation');
}catch(error){failure=error;}
finally{
 if(stopped){try{docker(['start',container]);}catch(error){failure??=error;}}
 await mkdir(resolve(root,'artifacts/weblab3/qa'),{recursive:true});
 await writeFile(resolve(root,'artifacts/weblab3/qa/redis-restart.json'),JSON.stringify({origin,container,passed:!failure,commands,steps,error:failure?.stack},null,2)+'\n');
}
if(failure){console.error(failure.stack);process.exitCode=1;}else console.log(`Redis restart PASS: ${steps.length} HTTP checks, volume retained`);
