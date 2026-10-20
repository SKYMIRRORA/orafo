from pathlib import Path
p=Path(__file__).resolve().parents[2]/'.local/frontend-work-story-method-execution-20261005-v1/studio/src/StoryMethodClient.ts'
s=p.read_text('utf8')
old="function retain(i:StoryIntent,receipt:StoryReceipt,live:StoryLive){guard(live);check(receipt.state!=='not_found');let record:StoryRecord={schemaVersion:1,intent:i,receipt};try{const old=journal.own(i);if(old.receipt&&old.receipt.state!=='received')check(same(old.receipt,receipt),'原终态回执与之前不同，请保留记录。');record={...old,receipt};journal.write(record,old);return{record,receipt,storageError:''}}catch(e){return{record,receipt,storageError:e instanceof Error?e.message:'已收到原回执，本机待补存。'}}}"
new="function retain(i:StoryIntent,receipt:StoryReceipt,live:StoryLive,old:StoryRecord){guard(live);check(receipt.state!=='not_found');if(old.receipt&&old.receipt.state!=='received')check(same(old.receipt,receipt),'原终态回执与之前不同，请保留原确认记录。');const record:StoryRecord={...old,receipt};try{journal.write(record,old);return{record,receipt,storageError:''}}catch(e){return{record,receipt,storageError:e instanceof Error?e.message:'已收到原回执，本机待补存。'}}}"
assert old in s;s=s.replace(old,new)
s=s.replace("journal.write({...old,intent:{...old.intent,state:'uncertain'}},old);guard(live);journal.own(i);","const uncertain:StoryRecord={...old,intent:{...old.intent,state:'uncertain'}};journal.write(uncertain,old);old=uncertain;guard(live);journal.own(i);")
s=s.replace('return retain(i,rejected,live)','return retain(i,rejected,live,old)').replace('return retain(i,r,live)','return retain(i,r,live,old)')
s=s.replace("return receipt.state==='not_found'?{record:r,receipt,storageError:''}:retain(i,receipt,live)","if(receipt.state==='not_found'){check(!r.receipt,'曾收到原操作回执，本次查询未能重新确认。');return{record:r,receipt,storageError:''}}return retain(i,receipt,live,r)")
s=s.replace('return retain(i,receipt,live)','return retain(i,receipt,live,old)').replace('retain(i,receipt,live);return post','retain(i,receipt,live,old);return post')
p.write_text(s,encoding='utf8')
