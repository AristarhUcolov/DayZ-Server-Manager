// Copyright (c) 2026 Aristarh Ucolov.
//
// The Steam account of the panel's SteamCMD — one SteamCMD and one account
// for Mods → Direct download and for Server updates. steamSignIn(ctl) is the
// account part of such a card: the sign-in form (the password goes to
// SteamCMD only, which keeps its own login token), the Steam Guard code step
// and signing in in a terminal on the server. It keeps what was typed and
// the code step across the card's redraws.
//   ctl.watch(promise) — starts a SteamCMD job and follows it
//   ctl.render()       — redraws the card
// The status object (st) is /api/workshop/dl/status's (or the "steam" part
// of /api/serverupdate/status): installed, user, loggedIn, saved, secure, exe.

// keepTyping draws anew (redraw) what a field stands in without the typist
// noticing: the field keeps the focus and the caret.
function keepTyping(host, redraw) {
  const el = document.activeElement;
  const typing = !!el && host.contains(el) && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA');
  let from = null, to = null;
  if (typing) try { from = el.selectionStart; to = el.selectionEnd; } catch (e) { /* no caret */ }
  redraw();
  if (!typing || !el.isConnected || document.activeElement === el) return;
  el.focus({ preventScroll: true });
  try { if (from != null) el.setSelectionRange(from, to); } catch (e) { /* no caret */ }
}

function steamSignIn(ctl) {
  let codeNeed = '';    // 'guard' | '2fa' after a sign-in asked for a code
  let lastUser = '';
  let lastPass = '';    // kept in memory for the code step only
  let termOpen = null;  // the terminal sign-in opened or closed by hand
  const userIn = h('input', { type: 'text', autocomplete: 'username', placeholder: t('wsdl.login.user'), 'aria-label': t('wsdl.login.user') });
  const passIn = h('input', { type: 'password', autocomplete: 'current-password', placeholder: t('wsdl.login.pass'), 'aria-label': t('wsdl.login.pass') });
  const codeIn = h('input', { type: 'text', inputmode: 'text', maxlength: '10', autocomplete: 'one-time-code', class: 'mono wsdl-code', 'aria-label': t('wsdl.code.label') });
  const termUser = h('input', { type: 'text', autocomplete: 'username', placeholder: t('wsdl.login.user'), 'aria-label': t('wsdl.login.user') });

  // Signing in in a terminal on the server: the way for a panel opened over
  // plain HTTP from another device (no password crosses the network), and
  // for Steam Guard trouble. SteamCMD keeps that sign-in; the panel checks it
  // by the account name.
  function terminalSignIn(st, busy) {
    if (!termUser.value) termUser.value = userIn.value || st.user || '';
    const exe = st.exe || '';
    const q = /\s/.test(exe) ? '"' + exe + '"' : exe;
    const cmdFor = (u) => q + ' +login ' + (u.trim() || 'ACCOUNT') + ' +quit';
    const cmd = h('code', { class: 'wsdl-cmd-text', text: cmdFor(termUser.value) });
    termUser.oninput = () => { cmd.textContent = cmdFor(termUser.value); };
    const box = h('details', { class: 'wsdl-term', open: termOpen == null ? !st.secure : termOpen }, [
      h('summary', { i18n: 'wsdl.term.title' }),
      h('p', { class: 'hint', text: t('wsdl.term.hint').replace('{btn}', t('wsdl.login.check')) }),
      h('div', { class: 'wsdl-cmd' }, [cmd, h('button', { class: 'secondary small', i18n: 'action.copy', onclick: () => copyText(cmd.textContent) })]),
      h('div', { class: 'row wsdl-row' }, [termUser, onEnter(h('button', { class: 'secondary', i18n: 'wsdl.login.check', disabled: busy,
        onclick: (e) => withBusy(e.currentTarget, async () => {
          const u = termUser.value.trim();
          if (!u) { toast(t('wsdl.term.needUser'), 'error'); return; }
          await ctl.watch(api.post('/api/workshop/dl/check', { user: u }));
        }) }), termUser)]),
    ]);
    box.addEventListener('toggle', () => { termOpen = box.open; });
    return box;
  }

  return {
    get codeNeed() { return codeNeed; },
    // SteamCMD keeps its own sign-in: after a panel restart (the login not
    // tried yet) its saved login counts — no password and no Steam Guard
    // code every time. A download it turns down asks for them again.
    signedIn(st) { return !!st.user && (st.loggedIn === true || (st.loggedIn == null && !!st.saved)); },
    // A sign-in or check job has ended: a code asked for, or done.
    jobDone(job) {
      const lr = (job && job.login) || {};
      if (lr.ok) { lastPass = ''; codeNeed = ''; passIn.value = ''; codeIn.value = ''; toast(t('wsdl.login.ok'), 'ok'); }
      else if (lr.need) {
        codeNeed = lr.need;
        // The code is the next thing to type.
        setTimeout(() => { if (codeIn.isConnected && noFocus()) codeIn.focus({ preventScroll: true }); }, 0);
      }
    },
    // The account step's content.
    view(st, busy) {
      const out = [];
      const signedIn = this.signedIn(st);
      if (!st.installed) {
        out.push(h('p', { class: 'hint', i18n: 'wsdl.login.afterTool' }));
      } else if (signedIn && !codeNeed) {
        out.push(h('div', { class: 'wsdl-signed' }, [
          h('span', { text: t('wsdl.login.as').replace('{user}', st.user) }),
          h('button', { class: 'secondary small', i18n: 'wsdl.login.check', disabled: busy,
            onclick: (e) => withBusy(e.currentTarget, () => ctl.watch(api.post('/api/workshop/dl/check', {}))) }),
          h('button', { class: 'secondary small', i18n: 'wsdl.login.forget', disabled: busy,
            onclick: (e) => withBusy(e.currentTarget, async () => {
              if (!(await confirmModal(t('wsdl.login.forgetConfirm'), { okText: t('wsdl.login.forget') }))) return;
              try { await api.post('/api/workshop/dl/forget', {}); await ctl.reload(); } catch (err) { handleErr(err); }
            }) }),
        ]));
      } else {
        if (!userIn.value) userIn.value = lastUser || st.user || '';
        codeIn.placeholder = t(codeNeed === '2fa' ? 'wsdl.code.2fa' : 'wsdl.code.mail');
        const go = (e) => withBusy(e.currentTarget, async () => {
          const u = userIn.value.trim();
          const p = codeNeed ? lastPass : passIn.value;
          if (!u || !p) { toast(t('wsdl.login.needBoth'), 'error'); return; }
          // SteamCMD reads "+…" as a command: such a password goes in a terminal.
          if (p.startsWith('+')) { termOpen = true; toast(t('wsdl.login.plus'), 'error'); ctl.render(); return; }
          lastUser = u; lastPass = p;
          passIn.value = ''; // only in memory, for a Steam Guard code step
          await ctl.watch(api.post('/api/workshop/dl/login', { user: u, password: p, code: codeNeed ? codeIn.value.trim() : '' }));
        });
        if (!st.secure) {
          // A password never crosses plain HTTP: sign in on the server itself.
          out.push(h('p', { class: 'warning-bar', i18n: 'wsdl.login.insecure' }));
        } else if (codeNeed) {
          out.push(h('p', { class: 'info-bar', i18n: codeNeed === '2fa' ? 'wsdl.code.2faHint' : 'wsdl.code.mailHint' }));
          out.push(h('div', { class: 'row wsdl-row' }, [codeIn, onEnter(h('button', { class: 'primary', i18n: 'wsdl.code.send', disabled: busy, onclick: go }), codeIn),
            h('button', { class: 'linkish', i18n: 'action.cancel', onclick: () => { codeNeed = ''; lastPass = ''; codeIn.value = ''; ctl.render(); } })]));
        } else {
          out.push(h('div', { class: 'row wsdl-row' }, [userIn, passIn, onEnter(h('button', { class: 'primary', i18n: 'wsdl.login.signin', disabled: busy, onclick: go }), userIn, passIn),
            // An account was used before: SteamCMD may still have its login.
            st.user && st.loggedIn == null ? h('button', { class: 'secondary', i18n: 'wsdl.login.check', disabled: busy,
              onclick: (e) => withBusy(e.currentTarget, () => ctl.watch(api.post('/api/workshop/dl/check', {}))) }) : null,
          ].filter(Boolean)));
          out.push(h('small', { class: 'hint', i18n: 'wsdl.login.why' }));
        }
        if (!codeNeed) out.push(terminalSignIn(st, busy));
      }
      return out;
    },
    // A sign-in or check in progress, or how it failed.
    jobLines(job, busy) {
      if (!job || (job.kind !== 'login' && job.kind !== 'check')) return [];
      if (busy) return [h('div', { class: 'wsdl-progress', i18n: 'wsdl.login.waiting' })];
      if (job.login && !job.login.ok && !job.login.need) {
        return [h('div', { class: 'warning-bar err-bar', text: t('wsdl.login.err.' + (job.login.reason || 'unknown')) + (job.login.detail ? ' (' + job.login.detail + ')' : '') })];
      }
      return [];
    },
  };
}
