// A mail server that delivers nothing: every message is written to a folder as JSON.
// node mail-catcher.js <port> <folder>. Listens on 127.0.0.1 only and accepts any login.
'use strict';
const net = require('net'), fs = require('fs'), path = require('path');

const decodeWords = s => s.replace(/\?=\s+=\?/g, '?==?').replace(/=\?([^?]+)\?([bq])\?([^?]*)\?=/gi, (_, cs, enc, t) =>
  decodeBody(enc.toLowerCase() === 'b' ? t : t.replace(/_/g, ' '), enc.toLowerCase() === 'b' ? 'base64' : 'quoted-printable', cs));

function decodeBody(text, encoding, charset) {
  let bytes;
  if (/base64/i.test(encoding)) bytes = Buffer.from(text, 'base64');
  else if (/quoted-printable/i.test(encoding)) bytes = Buffer.from(text.replace(/=\r?\n/g, '').replace(/=([0-9A-F]{2})/gi, (_, h) => String.fromCharCode(parseInt(h, 16))), 'latin1');
  else bytes = Buffer.from(text, 'latin1');
  return new TextDecoder(/ascii/i.test(charset || '') ? 'utf-8' : charset || 'utf-8').decode(bytes);
}

function parse(raw) {
  const cut = raw.search(/\r?\n\r?\n/);
  const head = (cut < 0 ? raw : raw.slice(0, cut)).replace(/\r?\n[ \t]+/g, ' ');
  const body = cut < 0 ? '' : raw.slice(cut).replace(/^\r?\n\r?\n/, '');
  const h = Object.fromEntries(head.split(/\r?\n/).map(l => [l.slice(0, l.indexOf(':')).toLowerCase(), l.slice(l.indexOf(':') + 1).trim()]));
  const type = h['content-type'] || 'text/plain';
  const boundary = /boundary="?([^";]+)"?/i.exec(type);
  if (boundary) return { h, parts: body.split('--' + boundary[1]).slice(1, -1).map(p => parse(p.replace(/^\r?\n/, ''))) };
  const file = /(?:file)?name="?([^";]+)"?/i.exec(h['content-disposition'] || '') || /name="?([^";]+)"?/i.exec(type);
  if (file) return { h, attachment: decodeWords(file[1]) };
  const charset = /charset="?([^";]+)"?/i.exec(type);
  return { h, type: type.split(';')[0], text: decodeBody(body, h['content-transfer-encoding'] || '', charset && charset[1]).replace(/\r\n/g, '\n').trimEnd() };
}

function message(from, to, raw) {
  const p = parse(raw), leaves = [];
  (function walk(x) { x.parts ? x.parts.forEach(walk) : leaves.push(x); })(p);
  const text = leaves.find(l => l.text !== undefined) || {};
  return { from, to, headerTo: decodeWords(p.h.to || ''), cc: decodeWords(p.h.cc || ''), subject: decodeWords(p.h.subject || ''),
    type: text.type || '', body: text.text || '', attachments: leaves.filter(l => l.attachment).map(l => l.attachment) };
}

function serve(port, folder) {
  fs.mkdirSync(folder, { recursive: true });
  let n = 0;
  return net.createServer(sock => {
    let buf = '', from = '', to = [], data = null, login = 0;
    const say = s => sock.write(s + '\r\n');
    sock.setEncoding('latin1');
    sock.on('error', () => {});
    sock.on('data', chunk => {
      buf += chunk;
      for (let i; (i = buf.indexOf('\r\n')) >= 0;) {
        const line = buf.slice(0, i); buf = buf.slice(i + 2);
        if (data) {
          if (line !== '.') { data.push(line.startsWith('..') ? line.slice(1) : line); continue; }
          fs.mkdirSync(folder, { recursive: true });
          const name = `${Date.now()}-${String(++n).padStart(4, '0')}.json`;
          fs.writeFileSync(path.join(folder, name), JSON.stringify(message(from, to, data.join('\r\n')), null, 1));
          data = null; from = ''; to = []; say('250 OK'); continue;
        }
        if (login) { login--; say(login ? '334 UGFzc3dvcmQ6' : '235 OK'); continue; }
        const verb = line.slice(0, 4).toUpperCase(), addr = (/<([^>]*)>/.exec(line) || [])[1] || '';
        if (verb === 'EHLO') sock.write('250-bench\r\n250-8BITMIME\r\n250 AUTH LOGIN PLAIN\r\n');
        else if (verb === 'AUTH') {
          if (/^AUTH LOGIN\s*$/i.test(line)) { login = 2; say('334 VXNlcm5hbWU6'); }
          else if (/^AUTH LOGIN /i.test(line)) { login = 1; say('334 UGFzc3dvcmQ6'); }
          else if (/^AUTH PLAIN\s*$/i.test(line)) { login = 1; say('334 '); }
          else say('235 OK');
        }
        else if (verb === 'MAIL') { from = addr; to = []; say('250 OK'); }
        else if (verb === 'RCPT') { to.push(addr); say('250 OK'); }
        else if (verb === 'DATA') { data = []; say('354 End with .'); }
        else if (verb === 'QUIT') { say('221 Bye'); sock.end(); }
        else say('250 OK');
      }
    });
    say('220 bench');
  }).listen(port, '127.0.0.1');
}

module.exports = { serve, message };
if (require.main === module) serve(Number(process.argv[2]), process.argv[3]);
