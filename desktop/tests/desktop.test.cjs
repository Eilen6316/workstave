// Exercise the built renderer, Electron preload and IPC against an isolated loopback fixture.
const { test } = require('node:test');
const assert = require('node:assert/strict');
const { createServer } = require('node:http');
const { mkdtempSync, writeFileSync, rmSync } = require('node:fs');
const { tmpdir } = require('node:os');
const { join } = require('node:path');
const { randomUUID } = require('node:crypto');
const { _electron } = require('playwright-core');

async function launch(t, respond, connect) {
  const dir = mkdtempSync(join(tmpdir(), 'workstave-ui-'));
  const token = randomUUID();
  const server = createServer(async (req, res) => {
    if (req.headers.authorization !== 'Bearer ' + token) return res.writeHead(401).end();
    const path = req.url.split('?')[0];
    if (path.endsWith('/events/stream')) {
      res.writeHead(200, { 'Content-Type': 'text/event-stream' });
      res.write(': connected\n\n');
      connect?.(res, req);
      return;
    }
    let raw = '';
    for await (const chunk of req) raw += chunk;
    const data = await respond(path, raw && JSON.parse(raw), req.url);
    res.writeHead(data?.error ? 409 : 200, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify(data ?? {}));
  });
  let app;
  t.after(async () => {
    await app?.close();
    server.close();
    server.closeAllConnections();
    rmSync(dir, { recursive: true, force: true });
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const url = 'http://127.0.0.1:' + server.address().port;
  writeFileSync(join(dir, 'daemon.json'), JSON.stringify({ url, token }), { mode: 0o600 });
  app = await _electron.launch({
    args: [...(process.env.GITHUB_ACTIONS ? ['--no-sandbox'] : []), '.', '--user-data-dir=' + dir],
    env: { ...process.env, WORKSTAVE_STATE_DIR: dir, WORKSTAVE_DEV_URL: '' },
  });
  const page = await app.firstWindow();
  page.setDefaultTimeout(7000);
  return page;
}

test(
  'switching chats ignores a late response and sends to the visible chat',
  { timeout: 30000 },
  async (t) => {
    const slow = Promise.withResolvers();
    const requested = Promise.withResolvers();
    const sent = [];
    const page = await launch(t, async (path, body) => {
      if (path === '/v1/works') return { works: [{ ID: 'w', MainHarness: 'codex', WorkingDir: '' }] };
      if (path.endsWith('/conversations'))
        return {
          conversations: [
            { ID: 'a', WorkID: 'w', Title: 'Alpha' },
            { ID: 'b', WorkID: 'w', Title: 'Beta' },
          ],
        };
      if (path.endsWith('/a/messages')) {
        requested.resolve();
        await slow.promise;
        return { messages: [{ ID: 'old', Role: 'assistant', Body: 'Stale message', CreatedAt: 1 }] };
      }
      if (path.endsWith('/b/messages')) {
        if (body) sent.push(body.body);
        return {
          messages: ['Beta message', ...sent].map((Body, i) => ({
            ID: String(i),
            Role: 'user',
            Body,
            CreatedAt: 1,
          })),
        };
      }
    });
    await page.locator('.chat-row.active').waitFor();
    await requested.promise;
    await page.locator('.chat-row').filter({ hasText: 'Beta' }).click();
    await page.getByText('Beta message', { exact: true }).first().waitFor();
    slow.resolve();
    await page.getByRole('button', { name: /^(Dark|Light) mode$/ }).click();
    const theme = await page.evaluate(() => localStorage.getItem('workstave.theme'));
    assert.ok(['light', 'dark'].includes(theme));
    assert.equal(await page.locator('html.dark').count(), Number(theme === 'dark'));
    assert.equal(await page.locator('.nx-bubble').first().innerText(), 'Beta message');
    await page.locator('textarea').fill('Send once');
    await page.locator('textarea').press('Enter');
    await page.locator('.nx-bubble').filter({ hasText: 'Send once' }).waitFor();
    assert.deepEqual(sent, ['Send once']);
  }
);

test(
  'first message creates one project and task errors preserve the goal',
  { timeout: 30000 },
  async (t) => {
    const works = [];
    const chats = [];
    const messages = [];
    const tasks = [];
    const page = await launch(t, (path, body) => {
      if (path === '/v1/harnesses') return { harnesses: [{ id: 'codex', installed: true, models: [] }] };
      if (path === '/v1/works') {
        if (!body) return { works };
        const work = { ID: 'new', MainHarness: body.harness, WorkingDir: '' };
        works.push(work);
        return work;
      }
      if (path.endsWith('/conversations')) {
        if (!body) return { conversations: chats };
        const chat = { ID: 'first', WorkID: 'new', Title: 'First chat' };
        chats.push(chat);
        return chat;
      }
      if (path.endsWith('/messages')) {
        if (body) messages.push({ ID: body.message_id, Role: 'user', Body: body.body, CreatedAt: 1 });
        return { messages };
      }
      if (path.endsWith('/tasks') && body) {
        tasks.push(body);
        return tasks.length === 1 ? { error: 'Please check your goal' } : { created: true };
      }
    });
    await page.locator('.harness-pill.active').filter({ hasText: 'Codex' }).waitFor();
    await page.locator('.im-center-actions .btn-sm').first().click();
    const input = page.locator('.nx-composer-input');
    assert.ok(await input.inputValue());
    assert.equal(works.length, 0);
    await input.fill('Plan a review');
    await input.press('Enter');
    await page.locator('.nx-bubble').filter({ hasText: 'Plan a review' }).waitFor();
    assert.equal(works.length, 1);
    assert.equal(works[0].MainHarness, 'codex');
    assert.equal(chats.length, 1);
    assert.equal(messages.length, 1);
    await page
      .locator('nav')
      .getByRole('button', { name: /^(Tasks|任务)$/ })
      .click();
    await page.getByRole('button', { name: /^(New Task|新建任务)$/ }).click();
    const goal = page.locator('.task-goal');
    await goal.fill('Review changes');
    const submit = page.locator('.form-card button[type=submit]');
    await submit.click();
    await page.getByRole('alert').filter({ hasText: 'Please check your goal' }).waitFor();
    assert.equal(await goal.inputValue(), 'Review changes');
    await submit.click();
    await goal.waitFor({ state: 'detached' });
    assert.deepEqual(
      tasks,
      Array(2).fill({ title: 'Review changes', goal: 'Review changes', harness: 'codex' })
    );
  }
);

test(
  'uncertain tasks require a note and recheck the attempt before retry',
  { timeout: 30000 },
  async (t) => {
    const task = {
      id: 'job',
      state: 'needs_reconciliation',
      work_id: 'w',
      title: 'Review',
      harness: 'codex',
      run_count: 1,
    };
    const decisions = [];
    const page = await launch(t, (path, body) => {
      if (path === '/v1/works') return { works: [{ ID: 'w', MainHarness: 'codex' }] };
      if (path.endsWith('/tasks')) return { tasks: [task] };
      if (path.endsWith('/tasks/job')) return { task, runs: [], artifacts: [] };
      if (path.endsWith('/reconcile')) {
        decisions.push(body);
        task.state = 'pending';
        return task;
      }
    });
    await page.locator('textarea').waitFor();
    await page
      .locator('nav')
      .getByRole('button', { name: /^(Tasks|任务)$/ })
      .click();
    const card = page.locator('.task-recovery');
    await card.locator('button').click();
    const retry = card.getByRole('button', { name: /^(Try again|重新执行)$/ });
    assert.ok(await retry.isDisabled());
    await card.locator('input').fill('Checked files');
    task.run_count++;
    await retry.click();
    await card.getByRole('alert').waitFor();
    assert.deepEqual(decisions, []);
    await card.locator('button').click();
    await card.locator('input').fill('No writes or live process');
    await retry.click();
    await card.waitFor({ state: 'detached' });
    assert.deepEqual(decisions, [{ resolution: 'retry', note: 'No writes or live process' }]);
  }
);

test(
  'setup shows detected assistants and leads to project configuration',
  { timeout: 30000 },
  async (t) => {
    const page = await launch(t, (path) => {
      if (path === '/v1/harnesses')
        return {
          harnesses: [
            { id: 'codex', installed: true, models: [] },
            { id: 'pi', installed: false, models: [] },
          ],
        };
    });
    await page.locator('.harness-pill.active').filter({ hasText: 'Codex' }).waitFor();
    await page.locator('.rail-brand-avatar').click();
    const setup = page.locator('.setup-check');
    await setup
      .locator('dl div')
      .filter({ hasText: 'Codex' })
      .filter({ hasText: /Detected|已检测到/ })
      .waitFor();
    await setup
      .locator('dl div')
      .filter({ hasText: /Not installed|未安装/ })
      .waitFor();
    await setup.locator('.btn-primary').click();
    await page.locator('.modal-sheet .harness-card.active').filter({ hasText: 'Codex' }).waitFor();
  }
);

test(
  'team drawer shows dependencies, current output, changes and pending cancellation',
  { timeout: 30000 },
  async (t) => {
    const job = {
      id: 'j',
      state: 'running',
      title: 'Write tests',
      harness: 'codex',
      depends_on: ['a'],
      worktree_branch: 'preview',
      current_run_id: 'r',
    };
    const page = await launch(t, (path) => {
      if (path === '/v1/works') return { works: [{ ID: 'w', MainHarness: 'codex' }] };
      if (path.endsWith('/usage')) return { total_runs: 0 };
      if (path.endsWith('/tasks'))
        return { tasks: [{ id: 'a', state: 'completed', title: 'Design' }, job] };
      if (path.endsWith('/console'))
        return { entries: [{ work_id: 'w', task_id: 'j', run_id: 'r', summary: 'Testing changes' }] };
      if (path.endsWith('/diff')) return { branch: 'preview', stat: 'example.ts | 2 ++' };
      if (path.endsWith('/cancel')) {
        job.cancel_requested = true;
        return { task: job, signal_sent: true };
      }
    });
    await page.getByRole('button', { name: /^(Team activity|实时协作)$/ }).click();
    const row = page.locator('.worker-row');
    await row.getByText(/Design/).waitFor();
    await row.getByText('Testing changes').waitFor();
    await row.locator('button').last().click();
    await row.getByText(/example.ts/).waitFor();
    await row.locator('button').first().click();
    await row.getByText(/awaiting observed stop|等待进程实际停止/).waitFor();
    assert.ok(job.cancel_requested);
  }
);

async function twoChats(t, respond) {
  return launch(t, (path, body, url) => {
    if (path === '/v1/works') return { works: [{ ID: 'w', MainHarness: 'codex', WorkingDir: '' }] };
    if (path.endsWith('/conversations')) return { conversations: [
      { ID:'a', WorkID:'w', Title:'Alpha' }, { ID:'b', WorkID:'w', Title:'Beta' }
    ] };
    return respond(path,body,url);
  });
}

test('return to a reading position and explicitly follow the latest message', {timeout:30000}, async t => {
  const page = await twoChats(t, path => {
    if (path.endsWith('/a/messages')) return {messages:Array.from({length:100},(_,i)=>({
      ID:String(i), Role:'user', Body:'Line '+i, CreatedAt:1
    }))};
    if (path.endsWith('/b/messages')) return {messages:[{ID:'b', Role:'user', Body:'Other room',CreatedAt:1}]};
  });
  await page.getByText('Line 99',{exact:true}).waitFor();
  const viewport = page.locator('.nx-transcript');
  await viewport.evaluate(el=>el.scrollTop=180);
  await page.locator('.nx-jump').waitFor();
  await page.locator('.chat-row').filter({hasText:'Beta'}).press('Enter');
  await page.getByText('Other room').waitFor();
  await page.locator('.chat-row').filter({hasText:'Alpha'}).click();
  await page.locator('.nx-jump').waitFor();
  assert.ok(Math.abs(await viewport.evaluate(el=>el.scrollTop)-180)<3);
  await page.locator('.nx-jump').click();
  await page.waitForFunction(()=>{const el=document.querySelector('.nx-transcript');return el.scrollHeight-el.scrollTop-el.clientHeight<3});
  await page.locator('.nx-composer-input').fill('long draft\n'.repeat(12));
  await page.waitForFunction(() => {
    const fade = document.querySelector('.nx-composer-fade').getBoundingClientRect();
    const el = document.querySelector('.nx-transcript');
    return fade.height > 100 && el.scrollHeight - el.scrollTop - el.clientHeight < 3 &&
      parseFloat(getComputedStyle(el.firstElementChild).paddingBottom) >= fade.height;
  });
  const last = await page.getByText('Line 99',{exact:true}).boundingBox();
  const composer = await page.locator('.nx-composer-fade').boundingBox();
  assert.ok(last && composer && last.y + last.height <= composer.y);
});

test('drafts survive switching, reload and failed sends without crossing chats', {timeout:30000}, async t => {
  const page = await twoChats(t, (path,body)=>body ? {error:'Send failed'} : {messages:[]});
  const select = name => page.locator('.chat-row').filter({hasText:name}).click();
  const input = page.locator('.nx-composer-input');
  await select('Alpha');
  await input.fill('alpha notes');
  await select('Beta');
  assert.equal(await input.inputValue(),'');
  await input.fill('beta notes');
  await input.press('Enter');
  await page.getByRole('alert').filter({hasText:'Send failed'}).waitFor();
  assert.equal(await input.inputValue(),'beta notes');
  await page.reload();
  await select('Alpha');
  assert.equal(await input.inputValue(),'alpha notes');
  await page.getByRole('button',{name:/^(Clear draft|清空草稿)$/}).click();
  await select('Beta');
  assert.equal(await input.inputValue(),'beta notes');
  await select('Alpha');
  assert.equal(await input.inputValue(),'');
});

test('ten thousand messages keep a bounded DOM at both ends', {timeout:30000}, async t => {
  const page = await twoChats(t, path => {
    if (path.endsWith('/a/messages')) return {messages:Array.from({length:10000},(_,i)=>({
      ID:String(i), Role:'user', Body:'History '+i, CreatedAt:1
    }))};
  });
  await page.getByText('History 9999',{exact:true}).waitFor();
  assert.ok(await page.locator('.nx-bubble').count()<100);
  await page.locator('.nx-transcript').evaluate(el=>el.scrollTop=0);
  await page.getByText('History 0',{exact:true}).waitFor();
  assert.ok(await page.locator('.nx-bubble').count()<100);
});

test('interleaved replies stay scoped to their runs and chats', {timeout:30000}, async t => {
  const ready = Promise.withResolvers();
  const page = await launch(t, path => {
    if(path === '/v1/works') return {works:[{ID:'w',MainHarness:'codex'}]};
    if(path.endsWith('/conversations')) return {conversations:[
      {ID:'a',WorkID:'w',Title:'Alpha'},{ID:'b',WorkID:'w',Title:'Beta'}
    ]};
  }, res=>ready.resolve(res));
  await page.locator('.chat-row.active').waitFor();
  const stream = await ready.promise;
  const send = (chat,run,delta) => {
    const frame = {work_id:'w',conversation_id:chat,run_id:run,event_type:delta?'live.delta':'live.clear',outcome:'completed',delta};
    stream.write('event: '+frame.event_type+'\ndata: '+JSON.stringify(frame)+'\n\n');
  };
  send('a','one','First');
  send('b','two','Other room');
  send('a','three','Parallel');
  send('a','one',' reply');
  await page.getByText('First reply').waitFor();
  assert.equal(await page.getByText('Other room').count(),0);
  send('a','one');
  await page.getByText('First reply').waitFor({state:'detached'});
  await page.getByText('Parallel').waitFor();
  await page.locator('.chat-row').filter({hasText:'Beta'}).click();
  await page.getByText('Other room').waitFor();
});

test('load older messages with a stable anchor and cache the previous chat', {timeout:30000}, async t => {
  const requests=[];
  const page = await twoChats(t, (path,_body,url) => {
    if(!path.endsWith('/a/messages')) return {};
    requests.push(url);
    const first = !url.includes('before=');
    return {has_more:first, messages:[{ID:first?'b/2':'a',Role:'user',Body:first?'More recent':'Earlier page',CreatedAt:1}]};
  });
  await page.locator('.history-more').click();
  await page.getByText('Earlier page').waitFor();
  assert.ok(requests.some(url=>url.includes('limit=100&before=b%2F2')));
  await page.locator('.chat-row').filter({hasText:'Beta'}).click();
  await page.locator('.chat-row').filter({hasText:'Alpha'}).click();
  await page.getByText('Earlier page').waitFor();
  await page.getByText('More recent').waitFor();
});

test('task events refresh task data without fetching unrelated messages', {timeout:30000}, async t => {
  const ready=Promise.withResolvers();
  let reads=0, tasks=0;
  const page=await launch(t,path=>{
    if(path==='/v1/works') return {works:[{ID:'w',MainHarness:'codex'}]};
    if(path.endsWith('/conversations')) return {conversations:[{ID:'a',WorkID:'w',Title:'Alpha'}]};
    if(path.endsWith('/messages')) {
      reads++;
      return {messages:[{ID:'1',Role:'user',Body:'Visible input',CreatedAt:1}]};
    }
    if(path.endsWith('/tasks')) {
      tasks++;
      return {tasks:tasks===1?[]:[{id:'t',state:'running',title:'Updated worker',harness:'codex'}]};
    }
    if(path.endsWith('/usage')) return {total_runs:0};
  },res=>ready.resolve(res));
  await page.getByText('Visible input').waitFor();
  await page.getByRole('button',{name:/^(Team activity|实时协作)$/}).click();
  const stream = await ready.promise;
  const before = reads;
  stream.write('event: task.created\ndata: '+JSON.stringify({work_id:'w',cursor:1,event_type:'task.created',task_id:'t'})+'\n\n');
  await page.getByText('Updated worker').waitFor();
  assert.equal(reads,before);
});

test('assistant tables and annotated code fences stay inside the bubble', async t => {
  const fence = String.fromCharCode(96).repeat(3);
  const body = ['| Name | Result |','| --- | --- |','| Build | **OK** |',
    fence+'ts title=example', 'x'.repeat(500), fence, '- ', '<img src=x>'].join('\n');
  const page = await twoChats(t, () => ({messages:[{ID:'m', Role:'assistant', Body:body, CreatedAt:1}]}));
  assert.equal(await page.locator('.md-table td strong').textContent(), 'OK');
  assert.equal(await page.locator('.md-pre code').textContent(), 'x'.repeat(500));
  assert.equal(await page.locator('.md-root img').count(), 0);
  assert.ok(await page.locator('.nx-bubble').evaluate(el => el.scrollWidth <= el.clientWidth + 1));
});

test('sidebar search navigates matches, clears and closes with Escape', async t => {
  const page = await twoChats(t, () => ({messages:[]}));
  await page.locator('.chat-row').first().waitFor();
  const open = page.locator('.sidebar-ring-btn[aria-expanded]');
  await open.click();
  const input = page.locator('.list-search-input');
  await input.fill('ALP');
  assert.equal(await page.locator('.quick-results mark').textContent(), 'Alp');
  await input.fill('w');
  assert.equal(await page.locator('.quick-results [role=option] span').textContent(), 'w');
  await input.fill('a');
  await input.press('ArrowDown');
  await input.press('Enter');
  await page.locator('.chat-row.active').filter({hasText:'Beta'}).waitFor();
  await open.click();
  await input.fill('missing');
  await page.locator('.quick-results [role=status]').waitFor();
  await input.press('Escape');
  assert.equal(await input.inputValue(), '');
  await input.press('Escape');
  await input.waitFor({state:'hidden'});
});

test('first history load respects reduced motion and cached chats stay visible', async t => {
  let release;
  const gate = new Promise(resolve => {release = resolve});
  const page = await twoChats(t, async path => {
    if (path.endsWith('/a/messages')) await gate;
    return {messages:[{ID:path, Role:'user', Body:path, CreatedAt:1}]};
  });
  try {
    await page.emulateMedia({reducedMotion:'reduce'});
    const skeleton = page.locator('.history-skeleton[aria-busy=true] span').first();
    await skeleton.waitFor();
    assert.equal(await skeleton.evaluate(el => getComputedStyle(el).animationName), 'none');
    assert.equal(await page.locator('.nx-empty-thread').count(), 0);
  } finally {release();}
  await page.locator('.nx-bubble').filter({hasText:'/a/messages'}).waitFor();
  await page.locator('.chat-row').filter({hasText:'Beta'}).click();
  await page.locator('.nx-bubble').filter({hasText:'/b/messages'}).waitFor();
  await page.locator('.chat-row').filter({hasText:'Alpha'}).click();
  assert.equal(await page.locator('.history-skeleton').count(),0);
});

test('compact dark chat keeps the editor, title and drawer controls accessible', async t => {
  const page = await twoChats(t, () => ({messages:[]}));
  await page.setViewportSize({width:900,height:600});
  await page.locator('.chat-row').first().waitFor();
  if (!await page.locator('html').evaluate(el => el.classList.contains('dark'))) {
    await page.locator('.im-rail button[title="Dark mode"]').click();
  }
  await page.locator('.nx-composer-input').fill('Compact draft');
  assert.ok(await page.locator('.nx-composer-input').evaluate(el=>el.clientWidth > 300));
  assert.equal(await page.locator(".nx-composer-bar").evaluate(el=>getComputedStyle(el).display), "grid");
  assert.ok(await page.locator('.nx-composer-bar').evaluate(el=>el.scrollWidth <= el.clientWidth));
  const title = await page.locator('.nx-room-pill').boundingBox();
  const controls = await page.locator('.nx-chat-side.end').boundingBox();
  assert.ok(title.x+title.width <= controls.x+1);
  await page.locator('.nx-chat-side.end button').last().click();
  await page.locator('.drawer-head button').click();
  await page.reload();
  await page.locator('html.dark .nx-composer-input').waitFor();
});

test('palette and window shortcuts preserve drafts and respect open dialogs', async t => {
  const page = await twoChats(t, () => ({messages:[]}));
  const draft = page.locator('.nx-composer-input');
  await page.locator('.chat-row.active').filter({hasText:'Alpha'}).waitFor();
  await draft.fill('keep my draft');
  await draft.press('Control+k');
  const commands = page.locator('.command-palette input');
  assert.ok(await page.locator('.command-content small').first().evaluate(el => el.offsetWidth > 0));
  await commands.fill('tasks');
  await commands.press('Enter');
  await page.locator('.rail-nav-list button').nth(1).and(page.locator('[aria-current=page]')).waitFor();
  await page.keyboard.press('Control+1');
  assert.equal(await draft.inputValue(),'keep my draft');
  await page.keyboard.press('Control+f');
  await page.locator('.im-list-pane input:focus').waitFor();
  await page.keyboard.press('Escape');
  await page.locator('.command-launcher').click();
  await commands.fill('setup');
  await commands.press('Enter');
  await page.locator('dialog.setup-check[open]').waitFor();
  await page.keyboard.press('Control+k');
  assert.equal(await page.locator('.command-palette').count(),0);
});

async function projectTasks(t, tasks, respond = () => {}) {
  const page = await twoChats(t, (path, body) => {
    if (path.endsWith('/tasks')) return {tasks};
    return respond(path, body);
  });
  await page.locator('.chat-row.active').waitFor();
  await page.locator('.rail-nav-list button').nth(1).click();
  await page.locator('.task-item-card').first().waitFor();
  return page;
}

test('collaboration flow ranks parallel inputs and isolates missing and circular dependencies',async t=>{
  const page=await projectTasks(t,[
    {id:'end',title:'Merge',depends_on:['a','b']},{id:'a',title:'Code'},{id:'b',title:'Tests'},
    {id:'x',title:'Loop',depends_on:['x']},{id:'y',title:'Lost',depends_on:['missing']}
  ].map(task=>({...task,harness:'codex',state:'waiting_deps'})));
  const nodes=page.locator('.flow-canvas button');
  assert.equal(await nodes.count(),3);
  assert.equal(await page.locator('.flow-canvas path').count(),2);
  assert.equal(await page.locator('.flow-unresolved button').count(),2);
  await nodes.filter({hasText:'Merge'}).click();
  assert.equal(await page.locator('.task-item-card:focus').getAttribute('id'),'task-end');
});

test('collaboration monitor limits main and worker output to their active runs',async t=>{
 const page=await twoChats(t,path=>{
   if(path.endsWith('/status')) return {main_state:'processing',active_item:{run_id:'m',conversation_id:'a'}};
   if(path.endsWith('/tasks')) return {tasks:[{id:'old',title:'Queued job',state:'pending'},{id:'job',title:'Now',state:'running',current_run_id:'r',harness:'codex'}]};
   if(path.endsWith('/console'))return {entries:[
    {work_id:'w',run_id:'m',role:'main',summary:'Planning'},
    {work_id:'w',task_id:'job',run_id:'r',summary:'Writing'},
    {work_id:'w',task_id:'job',run_id:'stale',summary:'Expired'}
   ]};
 });
 await page.locator('.nx-chat-side.end button').last().click();
 const panel=page.locator('.team-activity');
 await panel.getByText('Planning').waitFor();
 await panel.getByText('Writing').waitFor();
 assert.equal(await panel.getByText('Expired').count(),0);
 await panel.locator('input').check();
 assert.equal(await panel.locator('.worker-row').count(),1);
});

test('collaboration timeline orders persisted events, filters and ignores stale run results',async t=>{
 const ready=Promise.withResolvers();
 const page=await launch(t,path=>{
  if(path==='/v1/works')return {works:[{ID:'w',MainHarness:'codex'}]};
  if(path.endsWith('/tasks'))return {tasks:[{id:'x',state:'running',harness:'pi',title:'Checks'}]};
 },res=>ready.resolve(res));
 const stream=await ready.promise;
 await page.locator('.rail-nav-list button').nth(1).click();
 await page.locator('.activity-timeline summary').click();
 for(const [i,name] of ['work.paused','task.cancel_requested','task.run_finished'].entries()){
  stream.write('event: '+name+'\ndata: '+JSON.stringify({cursor:i+1,work_id:'w',task_id:i?'x':undefined,event_type:name,created_at:1700000000000,payload:'{"task_state":"completed","is_current_run":false}'})+'\n\n');
 }
 const rows=page.locator('.activity-timeline li');
 await rows.nth(2).waitFor();
 assert.match(await rows.first().innerText(),/Run ended|本次执行结束/);
 assert.doesNotMatch(await rows.first().innerText(),/Accepted|已完成/);
 await page.locator('.activity-timeline button').last().click();
 assert.equal(await rows.count(),2);
 assert.match(await rows.last().innerText(),/Cancellation requested|已申请取消/);
});

test('collaboration progress counts each state once and only accepted tasks as done',async t=>{
 const states=['completed','running','pending','waiting_deps','pending_acceptance','failed','cancelled','needs_reconciliation','future'];
 const page=await projectTasks(t,states.map((state,i)=>({id:'j'+i,title:state,state,harness:'pi',cancel_requested:i===1})));
 const progress=page.locator('.task-progress progress');
 assert.equal(await progress.getAttribute('value'),'1');
 assert.equal(await progress.getAttribute('max'),'9');
 const counts=page.locator('.progress-counts');
 assert.equal(await counts.locator('[data-bucket=waiting] b').textContent(),'2');
 assert.equal(await counts.locator('[data-bucket=running] b').textContent(),'1');
 assert.equal((await counts.locator('b').allTextContents()).reduce((a,b)=>a+Number(b),0),8);
});

test('collaboration delivery summary loads on demand and distinguishes missing evidence', async t=>{
 const task={id:'doc',title:'Readme',state:'pending_acceptance',harness:'pi',result_summary:'Wrote docs',worktree_branch:'docs'};
 let reads=0;
 const page=await projectTasks(t,[task,{id:'old',state:'completed',title:'Archived result',harness:'pi'}],path=>{
  if(path.endsWith('/tasks/doc')){
    reads++;
    return {task,artifacts:[{id:'a',verified:false,location:'report.md'}]};
  }
  if(path.endsWith('/diff'))return {has_worktree:true,branch:'docs',stat:'README.md | 3 +++',uncommitted_files:['notes.txt']};
  if(path.endsWith('/tasks/old'))return {error:'Unavailable'};
 });
 assert.equal(reads,0);
 await page.locator('.deliveries summary').click();
 const list=page.locator('.delivery-list');
 await list.getByText('report.md').waitFor();
 assert.match(await list.innerText(),/Unverified|未校验/);
 assert.match(await list.innerText(),/README.md/);
 assert.match(await list.innerText(),/notes.txt/);
 await list.getByRole('status').waitFor();
 assert.equal(reads,1);
});

test('collaboration attention center connects a blocked task to the failure without retrying',async t=>{
 const failed={id:'broken',title:'Compile',state:'failed',harness:'codex'};
 const writes=[];
 const page=await projectTasks(t,[failed,
   {id:'next',title:'Ship',state:'waiting_deps',depends_on:['broken']},
   {id:'later',title:'Later',state:'waiting_deps',depends_on:['next']},
   {id:'check',title:'Check',state:'pending_acceptance',needs_revalidation:true}
 ],(path,body)=>{
    if(body) writes.push(path);
    if(path.endsWith('/tasks/broken'))return {task:failed,runs:[{attempt:1,run_id:'r',output_text:'Build stopped',outcome:'failed'}]};
 });
 const center=page.locator('.attention-center');
 assert.equal(await center.locator('article').count(),3);
 await center.locator('.seg-btn').nth(1).click();
 assert.equal(await center.locator('article').count(),2);
 await center.locator('[data-reason=blocked] .drawer-link-btn').click();
 assert.equal(await page.locator('.task-item-card:focus').getAttribute('id'),'task-broken');
 await page.locator('#task-broken .task-meta-line button').last().click();
 assert.equal(await page.locator('.failed-run').textContent(),'Build stopped');
 await center.locator('.seg-btn').last().click();
 assert.equal(await center.locator('[data-reason=revalidate]').count(),1);
 assert.deepEqual(writes,[]);
});

test('workbench expands a project folder and previews text without rendering HTML',async t=>{
 const dir=mkdtempSync(join(tmpdir(),'project-files-'));
 t.after(()=>rmSync(dir,{recursive:true,force:true}));
 require('node:fs').mkdirSync(join(dir,'src'));
 writeFileSync(join(dir,'src','example.txt'),'<b>hello</b>');
 const work={ID:'w',MainHarness:'codex',WorkingDir:dir};
 const page=await launch(t,path=>path==='/v1/works'?{works:[work]}:path==='/v1/works/w'?{work}:undefined);
 await page.locator('.sidebar-self-label').filter({hasText:'w'}).waitFor();
 await page.keyboard.press('Control+5');
 await page.locator('.file-tree button').first().click();
 await page.getByText('example.txt',{exact:true}).click();
 await page.getByText('<b>hello</b>',{exact:true}).waitFor();
});

test('workbench groups Git files and pairs changed lines by hunk',async t=>{
 const patch=['diff --git a/a.ts b/a.ts','--- a/a.ts','+++ b/a.ts','@@ -7 +9 @@','-old','+new','diff --git a/b b/b','@@ -0,0 +1 @@','+extra'].join('\n');
 const page=await projectTasks(t,[{id:'j',title:'Diff',state:'completed',harness:'pi',worktree_branch:'branch'}],path=>path.endsWith('/diff')?{patch,branch:'branch'}:undefined);
 await page.locator('.task-meta-line button').first().click();
 const view=page.locator('.patch-view');
 await view.locator('summary').first().waitFor();
 assert.equal(await view.locator('summary').count(),2);
 await view.locator('button').last().click();
 const pair=view.locator('.patch-pair').filter({hasText:'old'});
 assert.deepEqual(await pair.locator('small').allTextContents(),['7','9']);
 assert.match(await pair.innerText(),/new/);
});

test('workbench tabs switch by keyboard and close without discarding drafts',async t=>{
 const page=await twoChats(t,()=>({messages:[]}));
 await page.locator('.chat-row.active').filter({hasText:'Alpha'}).waitFor();
 const input=page.locator('.nx-composer-input');
 await input.fill('saved draft');
 await page.locator('.chat-row').filter({hasText:'Beta'}).click();
 await page.locator('.chat-tabs [aria-current]').press('ArrowLeft');
 assert.equal(await input.inputValue(),'saved draft');
 await page.locator('.chat-tabs .current button').last().click();
 await page.locator('.chat-tabs').waitFor({state:'detached'});
 await page.locator('.chat-row.active').filter({hasText:'Beta'}).waitFor();
 await page.locator('.chat-row').filter({hasText:'Alpha'}).click();
 assert.equal(await input.inputValue(),'saved draft');
});

test('workbench separators drag, persist, resize by keyboard and reset',async t=>{
 const page=await twoChats(t,()=>({messages:[]}));
 await page.locator('.chat-row.active').waitFor();
 const pane=page.locator('.im-list-pane');
 const width=()=>pane.evaluate(el=>el.offsetWidth);
 const before=await width();
 const handle=page.locator('.resize-list');
 const box=await handle.boundingBox();
 await page.mouse.move(box.x+2,box.y+100);
 await page.mouse.down();
 await page.mouse.move(box.x-30,box.y+100,{steps:4});
 await page.mouse.up();
 assert.equal(await width(),before-32);
 await page.reload();
 await page.locator('.chat-row.active').waitFor();
 assert.equal(await width(),before-32);
 await handle.press('ArrowRight');
 assert.equal(await width(),before-16);
 await handle.press('Enter');
 assert.equal(await width(),before);
 await page.locator('.nx-chat-side.end button').last().click();
 await page.locator('.resize-drawer').waitFor();
});

test('workbench searches older messages across projects and opens the matching conversation',async t=>{
 const requests=[];
 const page=await launch(t,(path,body)=>{
  if(path==='/v1/works')return {works:['one','two'].map(ID=>({ID,MainHarness:'codex'}))};
  if(path.endsWith('/conversations'))return {conversations:path.includes('/two/')?[{ID:'b',Title:'Beta',WorkID:'two'},{ID:'c',Title:'Gamma',WorkID:'two'}]:[{ID:'a',Title:'Alpha',WorkID:'one'}]};
  if(path==='/v1/messages/search'){
    requests.push(body);
    return {hits:[{ID:body.before?'old':'first',Work:'two',Chat:'c',Title:'Gamma',Text:'📎 报告',Offset:2,Time:1000,Role:'user'}],more:!body.before};
  }
 });
 await page.locator('.chat-row.active').waitFor();
 await page.keyboard.press('Control+Shift+f');
 const dialog=page.locator('.message-search');
 await dialog.locator('input').fill('报告');
 await dialog.locator('input').press('Enter');
 await dialog.locator('.hit-list button').nth(1).click();
 await dialog.locator('mark').nth(1).click();
 assert.deepEqual(requests,[{query:'报告'},{query:'报告',before:'first'}]);
 await page.locator('.chat-row.active').filter({hasText:'Gamma'}).waitFor();
 assert.equal(await page.locator('.search-excerpt span').textContent(),'📎 报告');
});

test('workbench favorites and pins remain independent and survive reload',async t=>{
 const page=await launch(t,path=>path==='/v1/works'?{works:['Alpha','Beta','Gamma','Delta','Extra'].map(ID=>({ID,MainHarness:'codex'}))}:undefined);
 const menu=page.locator('.sidebar-self-btn');
 await page.locator('.nx-tile').first().waitFor();
 await menu.click();
 const row=name=>page.locator('.work-menu-row').filter({hasText:name});
 await row('Extra').locator('.mark-favorite').click();
 await row('Beta').locator('.mark-pin').click();
 await page.locator('.favorite-filter input').check();
 assert.equal(await page.locator('.work-menu-row').count(),1);
 assert.equal(await page.locator('.work-menu-name').textContent(),'Extra');
 await page.reload();
 await page.locator('.nx-tile').first().waitFor();
 assert.match(await page.locator('.nx-tile-name').first().textContent(),/Beta/);
 await menu.click();
 await row('Beta').locator('.mark-pin').click();
 assert.match(await page.locator('.nx-tile-name').first().textContent(),/Extra/);
});

test('ease first-run guide can finish, persist and reopen without sending',async t=>{
 const writes=[];
 const page=await launch(t,(path,body)=>{
  if(body)writes.push(path);
  if(path==='/v1/works')return {works:[]};
  if(path==='/v1/harnesses')return {harnesses:[{id:'codex',installed:true}]};
 });
 const next=page.locator('.welcome-guide .btn-primary');
 for(let i=0;i<3;i++)await next.click();
 await page.locator('.nx-composer-input:focus').waitFor();
 await page.reload();
 await page.locator('.guide-reopen').click();
 await next.waitFor();
 assert.deepEqual(writes,[]);
});

test('ease remembers an installed default and falls back if it disappears',async t=>{
 let pi=true;
 const page=await launch(t,path=>{
  if(path==='/v1/harnesses')return {harnesses:[{id:'codex',installed:true,models:[]},{id:'pi',installed:pi,models:[]}]};
 });
 await page.locator('.harness-pill.active').filter({hasText:'Codex'}).waitFor();
 await page.locator('.rail-brand-avatar').click();
 await page.locator('.assistant-default').selectOption('pi');
 await page.reload();
 await page.locator('.harness-pill.active').filter({hasText:/Pi/i}).waitFor();
 pi=false;
 await page.reload();
 await page.locator('.harness-pill.active').filter({hasText:'Codex'}).waitFor();
});

test('ease templates append editable criteria without sending or overwriting a goal',async t=>{
 const writes=[];
 const page=await twoChats(t,(path,body)=>{if(body)writes.push(path)});
 await page.locator('.chat-row.active').waitFor();
 await page.keyboard.press('Control+2');
 await page.locator('.chat-header-actions button').click();
 const goal=page.locator('.task-goal');
 await goal.fill('Account picker');
 await page.locator('.task-templates button').nth(2).click();
 assert.match(await goal.inputValue(),/^Account picker\n.+/);
 const criteria=page.locator('.form-card details input').nth(1);
 assert.ok(await criteria.inputValue());
 await criteria.fill('Test both keyboard paths');
 assert.deepEqual(writes,[]);
});

test('ease a project description suggests a name and creates only an unsent draft',async t=>{
 const works=[],chats=[],sent=[];
 const page=await launch(t,(path,body)=>{
  if(path==='/v1/harnesses')return {harnesses:[{id:'codex',installed:true,models:[]}]};
  if(path==='/v1/works'){
   if(!body)return {works};
   const item={ID:body.id,MainHarness:body.harness};works.push(item);return item;
  }
  if(path.endsWith('/conversations')){
   if(!body)return {conversations:chats};
   const chat={ID:'first',WorkID:works[0].ID};chats.push(chat);return chat;
  }
  if(path.endsWith('/messages')&&body)sent.push(body);
 });
 await page.locator('.harness-pill.active').filter({hasText:'Codex'}).waitFor();
 await page.locator('.rail-brand-avatar').click();
 await page.locator('.setup-check .btn-primary').click();
 const goal=page.locator('.project-goal');
 await goal.fill('Build a weather dashboard, include forecasts');
 const name=page.locator('.modal-sheet input').first();
 assert.equal(await name.inputValue(),'weather-dashboard');
 await name.fill('forecast');
 await goal.fill('帮我开发一个天气看板，包含预报');
 await page.locator('.modal-sheet button[type=submit]').click();
 await page.locator('.chat-row.active').waitFor();
 assert.equal(works[0].ID,'forecast');
 assert.equal(await page.locator('.nx-composer-input').inputValue(),'帮我开发一个天气看板，包含预报');
 assert.deepEqual(sent,[]);
});

test('ease suggests installed assistants from accepted work and waits for explicit selection',async t=>{
 const submissions=[];
 const page=await launch(t,(path,body)=>{
  if(path==='/v1/works')return {works:[{ID:'w',MainHarness:'codex'}]};
  if(path==='/v1/harnesses')return {harnesses:['codex','pi','claude-code'].map(id=>({id,installed:id!=='claude-code',models:[]}))};
  if(path.endsWith('/tasks')){
   if(body){submissions.push(body);return {created:true}}
   return {tasks:['pi','claude-code','claude-code'].map((harness,i)=>({work_id:'w',id:'job'+i,title:'Write tests',harness,state:'completed'}))};
  }
 });
 await page.locator('.sidebar-self-label').filter({hasText:'w'}).waitFor();
 await page.keyboard.press('Control+2');
 await page.locator('.task-item-card').first().waitFor();
 await page.locator('.chat-header-actions button').click();
 await page.locator('.task-goal').fill('test coverage');
 await page.locator('.recommend-row button').click();
 assert.equal(submissions.length,0);
 await page.locator('.form-card button[type=submit]').click();
 await page.locator('.task-goal').waitFor({state:'detached'});
 assert.equal(submissions[0].harness,'pi');
});

test('ease resumes tabs, the previous chat and its unsent draft after reload',async t=>{
 const page=await twoChats(t,()=>({messages:[]}));
 await page.locator('.chat-row').filter({hasText:'Beta'}).click();
 await page.locator('.chat-tabs').waitFor();
 await page.locator('.nx-composer-input').fill('resume notes');
 await page.reload();
 await page.locator('.resume-row button').first().click();
 await page.locator('.chat-row.active').filter({hasText:'Beta'}).waitFor();
 assert.equal(await page.locator('.chat-tabs > div').count(),2);
 assert.equal(await page.locator('.nx-composer-input').inputValue(),'resume notes');
});

test('ease alerts on new task outcomes without replaying old results',async t=>{
 const ready=Promise.withResolvers();
 let state='running';
 const page=await launch(t,path=>{
  if(path==='/v1/works')return {works:[{ID:'w',MainHarness:'codex'}]};
  if(path.endsWith('/tasks'))return {tasks:[{id:'job',state,title:'Tests',harness:'codex',work_id:'w'}]};
 },res=>ready.resolve(res));
 await page.locator('.sidebar-self-label').filter({hasText:'w'}).waitFor();
 await page.keyboard.press('Control+2');
 await page.locator('.task-item-card').waitFor();
 await page.locator('.rail-brand-avatar').click();
 assert.equal(await page.locator('.native-alerts').isChecked(),false);
 await page.locator('.native-alerts').check();
 await page.keyboard.press('Escape');
 state='pending_acceptance';
 const stream=await ready.promise;
 stream.write('event: task.run_finished\ndata: '+JSON.stringify({work_id:'w',cursor:1,event_type:'task.run_finished',task_id:'job'})+'\n\n');
 await page.locator('.task-alert .drawer-link-btn').click();
 await page.reload();
 await page.locator('.sidebar-self-label').filter({hasText:'w'}).waitFor();
 await page.keyboard.press('Control+2');
 await page.locator('.task-item-card').waitFor();
 assert.equal(await page.locator('.task-alert').count(),0);
 await page.locator('.rail-brand-avatar').click();
 assert.ok(await page.locator('.native-alerts').isChecked());
});
