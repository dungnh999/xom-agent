// One disposable container per build or preview. Stdio is the only control channel.
import { gzipSync, gunzipSync } from 'node:zlib';
import { networkInterfaces } from 'node:os';
import { spawn, execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { createInterface } from 'node:readline';
import { mkdirSync, writeFileSync, readFileSync, existsSync, symlinkSync, readdirSync, lstatSync } from 'node:fs';
import { resolve, relative, dirname, extname } from 'node:path';
import { firefox } from 'playwright';
import { build } from 'vite';

const root = '/tmp/source';
const lines = createInterface({ input: process.stdin, crlfDelay: Infinity });
let log = '';
let page, browser, api, download, files, site;
const note = value => { log = (log + String(value) + '\n').slice(-8192); };
const reply = value => process.stdout.write(JSON.stringify({ ...value, log }) + '\n');
const check = (test, reason) => { if (!test) throw new Error(reason); };
const dir = name => resolve(root, name);

function unpack(source) {
  check(process.getuid() !== 0 && Object.keys(source).length <= 512, 'invalid environment');
  const status = readFileSync('/proc/self/status','utf8');
  check(/^NoNewPrivs:\s+1$/m.test(status) && /^Seccomp:\s+2$/m.test(status) &&
    /^CapEff:\s+0+$/m.test(status), 'missing process isolation');
  check(Object.values(networkInterfaces()).flat().every(address => address.internal), 'external network');
  check(!existsSync('/var/run/docker.sock') && !existsSync('/data') && !existsSync('/run/xom-agent'), 'private mount');
  mkdirSync(root);
  for (const [name, content] of Object.entries(source)) {
    const file = dir(name);
    check(file.startsWith(root + '/') && relative(root, file) === name, 'invalid file path');
    mkdirSync(dirname(file), { recursive: true });
    const binary = /\.(png|jpg|jpeg|webp|ico|gif|woff2?|ttf)$/i.test(name);
    writeFileSync(file, binary ? Buffer.from(content.slice(7), 'base64') : content, {flag:'wx'});
  }
  symlinkSync('/opt/runner/node_modules', dir('node_modules'));
}

const execFileAsync = promisify(execFile);
async function run(command, args, cwd = root, timeout = 60000) {
  note([command,...args].join(' '));
  try {
    const child = execFileAsync(command, args, {cwd,timeout,maxBuffer:128*1024,killSignal:'SIGKILL'});
    child.child.stdin.end();
    const out = await child;
    note(out.stdout.slice(-4096));
  } catch (error) {
    note(error.stdout?.toString().slice(-2048) ?? '');
    note(error.stderr?.toString().slice(-4096) ?? '');
    throw new Error('Command failed: ' + command);
  }
}

function collect(folder, prefix = '') {
  const output = Object.create(null);
  let bytes = 0;
  function visit(current) {
    for (const entry of readdirSync(current, {withFileTypes:true})) {
      const file = resolve(current,entry.name);
      if (entry.isDirectory()) { visit(file); continue; }
      check(entry.isFile(), 'invalid output');
      bytes += lstatSync(file).size;
      check(bytes <= 4*1024*1024 && Object.keys(output).length < 512, 'output too large');
      output[prefix + relative(folder,file)] = readFileSync(file).toString('base64');
    }
  }
  visit(folder);
  return output;
}

async function compile() {
  const web = files['frontend/index.html'] ? dir('frontend') : root;
  const go = files['backend/go.mod'] ? dir('backend') : files['go.mod'] ? root : null;
  const hasWeb = existsSync(resolve(web,'index.html'));
  check(go || hasWeb, 'Missing index.html or go.mod');
  let output = Object.create(null);
  if (hasWeb) {
    const ts = Object.keys(files).filter(name => /\.tsx?$/.test(name));
    if (ts.length) {
      await run('/opt/runner/node_modules/.bin/tsc',['--noEmit','--skipLibCheck','--target','ES2022',
        '--module','ESNext','--moduleResolution','bundler','--jsx','react-jsx',...ts]);
    }
    for (const name of Object.keys(files).filter(name=>/\.[cm]?js$/.test(name))) {
      await run('node',['--check',name],root,5000);
    }
    const tests = Object.keys(files).filter(name=>/\.test\.[cm]?js$/.test(name));
    if (tests.length) await run('node',['--test','--test-concurrency=1',...tests],root,20000);
    if (ts.length || /type\s*=\s*["']module/i.test(readFileSync(resolve(web,'index.html'),'utf8'))) {
      note('vite build');
      await build({root:web,configFile:false,envFile:false,logLevel:'silent',
        css:{postcss:{plugins:[]}},esbuild:{jsx:'automatic'},build:{outDir:'/tmp/web',emptyOutDir:true}});
      output = collect('/tmp/web');
    } else {
      for (const name of Object.keys(files)) {
        const asset = relative(web,dir(name));
        if (asset.startsWith('../') || !/\.(html|css|js|mjs|png|webp|gif|jpe?g|ico|svg|woff2?|ttf)$/i.test(asset)) continue;
        output[asset] = readFileSync(dir(name)).toString('base64');
      }
    }
    check(output['index.html'], 'missing web build');
  }
  if (go) {
    await run('go',['test','-trimpath','-tags','libsqlite3','-timeout','20s','./...'],go,90000);
    await run('go',['build','-trimpath','-ldflags=-s -w','-tags','libsqlite3','-o','/tmp/api','.'],go,90000);
    check(lstatSync('/tmp/api').size <= 16*1024*1024, 'API binary too large');
    output['$api'] = gzipSync(readFileSync('/tmp/api'),{level:2}).toString('base64');
  }
  check(JSON.stringify(output).length <= 12*1024*1024, 'artifact too large');
  note('Build OK');
  return output;
}

const mime = {'.html':'text/html; charset=utf-8','.css':'text/css','.js':'application/javascript',
  '.mjs':'application/javascript','.svg':'image/svg+xml','.png':'image/png','.jpg':'image/jpeg',
  '.jpeg':'image/jpeg','.gif':'image/gif','.webp':'image/webp','.woff2':'font/woff2'};
async function startPreview(width,height) {
  const go = files['backend/go.mod'] ? dir('backend') : files['go.mod'] ? root : null;
  if (go) {
    check(site.$api, 'Missing API artifact');
    const binary = gunzipSync(Buffer.from(site.$api,'base64'),{maxOutputLength:16*1024*1024});
    delete site.$api;
    writeFileSync('/tmp/api', binary, {mode:0o700,flag:'wx'});
    api = spawn('/tmp/api',[],{cwd:go,env:{PORT:'8090',HOME:'/tmp',PATH:'/usr/bin:/bin'},stdio:['ignore','pipe','pipe']});
    api.stdout.on('data',note);
    api.stderr.on('data',note);
    api.on('exit',code=>note('API exit '+code));
  }
  browser = await firefox.launch({headless:true});
  page = await browser.newPage({viewport:{width,height},serviceWorkers:'block',acceptDownloads:true});
  page.setDefaultTimeout(4000);
  page.on('console',message=>note(message.text()));
  page.on('pageerror',error=>note(error.message));
  page.on('download',item=>{download=item});
  page.on('filechooser',chooser=>{page.uploadTarget=chooser.element()});
  const origin='http://127.0.0.1:8090';
  await page.route('**/*',async route=>{
    const url = new URL(route.request().url());
    if (url.origin !== origin) return route.abort();
    if (go && url.pathname.startsWith('/api/')) return route.continue();
    const name = url.pathname === '/' ? 'index.html' : decodeURIComponent(url.pathname.slice(1));
    if (!Object.hasOwn(site,name)) return route.fulfill({status:404,body:'Not found'});
    return route.fulfill({contentType:mime[extname(name)] ?? 'application/octet-stream',body:Buffer.from(site[name],'base64')});
  });
  await page.goto(origin+(site['index.html'] ? '/' : '/api/health'));
  note('Firefox ready');
}

async function interact(input) {
  const {action,x,y,width}=input;
  const heights = {1440:960,834:1112,390:844};
  if (action==='open') await startPreview(width,heights[width]);
  else if (action==='resize') await page.setViewportSize({width,height:heights[width]});
  else if (action==='click') await page.mouse.click(x,y);
  else if (action==='drag') {
    await page.mouse.move(x,y);
    await page.mouse.down();
    try { await page.mouse.move(input.toX,input.toY,{steps:8}); }
    finally { await page.mouse.up(); }
  } else if (action==='scroll') {
    await page.mouse.move(x,y);
    await page.mouse.wheel(input.deltaX ?? 0,input.deltaY ?? 0);
  }
  else if (action==='key') await page.keyboard.press(input.key);
  else if (action==='text') await page.keyboard.insertText(input.text);
  else if (action==='upload') {
    const target=page.uploadTarget ?? page.locator('input[type=file]').first();
    const file = input.file ?? {...input.image,name:input.image.mediaType==='image/png'?'input.png':'input.jpg'};
    await target.setInputFiles({name:file.name,mimeType:file.mediaType,buffer:Buffer.from(file.data,'base64')});
    page.uploadTarget=null;
  } else check(action==='refresh','invalid action');
  await page.waitForTimeout(160);
  const frame=(await page.screenshot({type:'jpeg',quality:82})).toString('base64');
  let exported, exportName;
  if (download) {
    const item = download;
    download=null;
    const path=await item.path();
    if (path && lstatSync(path).size<=4*1024*1024) {
      exportName=item.suggestedFilename().replace(/[^\p{L}\p{N} ._-]/gu,'_').slice(0,120).trim() || 'preview.bin';
      exported=readFileSync(path).toString('base64');
    } else note('Download exceeds 4 MiB');
    await item.delete();
  }
  reply({ok:true,frame,exported,exportName});
}

try {
  for await (const line of lines) {
    check(line.length < 20*1024*1024,'request too large');
    const input=JSON.parse(line);
    if (!files) {
      files=input.files;
      unpack(files);
      if (input.action==='build') {
        const deadline=setTimeout(()=>process.exit(124),300000);
        deadline.unref();
        const web=await compile();
        clearTimeout(deadline);
        reply({ok:true,web});
        break;
      }
      check(input.action==='open','expected open');
      site=input.web ?? {};
    }
    await interact(input);
  }
} catch(error) {
  note(error.message);
  reply({ok:false});
} finally {
  api?.kill('SIGKILL');
  await browser?.close();
  lines.close();
  process.stdin.destroy();
}
