const { test } = require('node:test');
const assert = require('node:assert/strict');
const { createServer } = require('node:http');
const { readStream } = require('../electron/stream.cjs');

test('resume after EOF skips replayed events and does not advance the cursor on live frames', async t => {
  const requests = [];
  const server = createServer((req,res) => {
    requests.push(req.headers['last-event-id']);
    res.writeHead(200, {'Content-Type':'text/event-stream'});
    res.write(': keepalive\r\n\r\ndata: {"work_id":"w","cursor":4}\r\n\r\n');
    res.write('data: {"work_id":"w","event_type":"live.console","seq":38}\n\n');
    if (requests.length === 2) res.write('data: {"work_id":"w","cursor":9}\n\n');
    res.end();
  });
  await new Promise(resolve => server.listen(0,'127.0.0.1',resolve));
  t.after(()=>{ server.close(); server.closeAllConnections(); });
  const info = {url:'http://127.0.0.1:'+server.address().port,token:'fixture'};
  const events = [];
  for (let i=0; i<2; i++) {
    await assert.rejects(readStream({
      info, workID:'w', afterCursor:events.at(-1)||0, signal:new AbortController().signal,
      emit:(kind,evt)=>{if(kind==='event') events.push(evt.cursor);}
    }), /stream closed/);
  }
  assert.deepEqual(requests,[undefined,'4']);
  assert.deepEqual(events,[4,9]);
});
