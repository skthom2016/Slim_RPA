// A stand-in for the Microsoft sign-in and Graph sendMail: delivers nothing, writes each mail to a
// folder as JSON, in the form of mail-catcher.js. node fake-graph.js <port> <folder>. 127.0.0.1 only.
'use strict';
const http = require('http'), fs = require('fs'), path = require('path');

function serve(port, folder) {
  let n = 0;
  return http.createServer((req, res) => {
    const chunks = [];
    req.on('data', c => chunks.push(c));
    req.on('end', () => {
      const reply = (code, body) => { res.writeHead(code, { 'Content-Type': 'application/json' }); res.end(body ? JSON.stringify(body) : ''); };
      const url = new URL(req.url, 'http://localhost');
      if (req.method === 'POST' && url.pathname.endsWith('/oauth2/v2.0/token'))
        return reply(200, { access_token: 'bench-token', expires_in: 3600, token_type: 'Bearer' });
      const send = /\/users\/([^/]+)\/sendMail$/.exec(url.pathname);
      if (req.method !== 'POST' || !send) return reply(404, { error: { code: 'ErrorItemNotFound' } });
      if (req.headers.authorization !== 'Bearer bench-token') return reply(401, { error: { code: 'InvalidAuthenticationToken' } });
      const m = JSON.parse(Buffer.concat(chunks).toString('utf8')).message;
      const list = r => (r || []).map(x => x.emailAddress.address);
      fs.mkdirSync(folder, { recursive: true });
      fs.writeFileSync(path.join(folder, `${Date.now()}-g${String(++n).padStart(4, '0')}.json`), JSON.stringify({
        from: decodeURIComponent(send[1]), to: [...list(m.toRecipients), ...list(m.ccRecipients)],
        headerTo: list(m.toRecipients).join(', '), cc: list(m.ccRecipients).join(', '), subject: m.subject,
        type: 'text/plain', body: m.body.content.replace(/\r\n/g, '\n').trimEnd(), attachments: (m.attachments || []).map(a => a.name),
      }, null, 1));
      reply(202);
    });
  }).listen(port, '127.0.0.1');
}

module.exports = { serve };
if (require.main === module) serve(Number(process.argv[2]), process.argv[3]);
