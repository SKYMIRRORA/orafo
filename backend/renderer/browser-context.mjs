export async function restrictedContext(browser){
  const blocked=[];
  const context=await browser.newContext({viewport:{width:1920,height:1350},deviceScaleFactor:1,locale:'zh-CN',timezoneId:'UTC',colorScheme:'light',reducedMotion:'reduce',serviceWorkers:'block',acceptDownloads:false});
  await context.route('**/*',route=>{blocked.push({kind:'request',url:route.request().url()});return route.abort('blockedbyclient');});
  await context.routeWebSocket('**/*',socket=>{blocked.push({kind:'websocket',url:socket.url()});socket.close();});
  const page=await context.newPage();
  await page.setContent('<!doctype html><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src \'none\'; script-src \'unsafe-inline\'; img-src blob:; font-src blob:; connect-src \'none\'; style-src \'none\'; worker-src \'none\'; frame-src \'none\'; base-uri \'none\'; form-action \'none\'">');
  return {context,page,blocked};
}
